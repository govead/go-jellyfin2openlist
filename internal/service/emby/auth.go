package emby

import (
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/config"
	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/constant"
	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/util/https"
	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/util/logs"
	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/util/strs"
	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/util/urls"

	"github.com/gin-gonic/gin"
)

// AuthUri 鉴权地址
//
// 通过此 uri, 可以判断出客户端传递的 api_key 是否是被 emby 服务器认可的
const AuthUri = "/emby/Auth/Keys"

// validApiKeys 已经校验通过的 api_key, 下次就不再校验
//
// 这个 map 不会进行大小限制, 考虑到 emby 原服务器中合法的 api_key 个数不是无限个
// 所以这里也不用限制太多
var validApiKeys = sync.Map{}

// ApiKeyType 标记 emby 支持的不同种 api_key 传递方式
type ApiKeyType string

const (
	Query  ApiKeyType = "query"  // query 参数中的 api_key
	Header ApiKeyType = "header" // 请求头中的 Authorization
)

const (
	QueryApiKeyName             = "api_key"
	QueryJellyfinApiKeyName     = "ApiKey"
	QueryTokenName              = "X-Emby-Token"
	HeaderAuthName              = "Authorization"
	HeaderFullAuthName          = "X-Emby-Authorization"
	HeaderMediaBrowserTokenName = "X-MediaBrowser-Token"
)

// JellyfinAuthUri Jellyfin 鉴权地址, 任意已登录用户及 API 密钥均可访问
const JellyfinAuthUri = "/System/Info"

const UnauthorizedResp = "Access token is invalid or expired."

// AuthorizationTokenExtractReg 匹配 Authorization 头中 Token 字段
var AuthorizationTokenExtractReg = regexp.MustCompile(`(?i)token="([^"]+)"`)

// subtitleExt 记录字幕文件扩展名, 不对字幕请求进行拦截
var subtitleExt = map[string]struct{}{
	".ass": {},
	".srt": {},
	".sub": {},
	".ssa": {},
	".vtt": {},
}

// ApiKeyChecker 对指定的 api 进行鉴权
//
// 该中间件会将客户端传递的 api_key 发送给 emby 服务器, 如果 emby 返回 401 异常
// 说明这个 api_key 是客户端伪造的, 阻断客户端的请求
func ApiKeyChecker() gin.HandlerFunc {

	patterns := []*regexp.Regexp{
		regexp.MustCompile(constant.Reg_ResourceStream),
		regexp.MustCompile(constant.Reg_PlaybackInfo),
		regexp.MustCompile(constant.Reg_ItemDownload),
		regexp.MustCompile(constant.Reg_ItemSyncDownload),
		regexp.MustCompile(constant.Reg_ProxyPlaylist),
		regexp.MustCompile(constant.Reg_ProxyTs),
		regexp.MustCompile(constant.Reg_ProxySubtitle),
		regexp.MustCompile(constant.Reg_ShowEpisodes),
		regexp.MustCompile(constant.Reg_UserItems),
	}

	return func(c *gin.Context) {
		// 1 取出 api_key
		kType, kName, apiKey := getApiKey(c)

		// 2 如果该 key 已经是被信任的, 跳过校验
		if _, ok := validApiKeys.Load(apiKey); ok {
			return
		}

		// 3 判断当前请求的 uri 是否需要被校验
		needCheck := false
		for _, pattern := range patterns {
			if pattern.MatchString(c.Request.RequestURI) {
				needCheck = true
				break
			}
		}

		// 排除字幕文件
		ext := strings.ToLower(filepath.Ext(c.Request.RequestURI))
		if queryStartIdx := strings.Index(ext, "?"); queryStartIdx != -1 {
			ext = ext[:queryStartIdx]
		}
		if _, ok := subtitleExt[ext]; ok {
			needCheck = false
		}

		if !needCheck {
			return
		}

		if config.C.Emby.IsJellyfin() {
			if !validateJellyfinApiKey(apiKey) {
				c.String(http.StatusUnauthorized, "鉴权失败")
				c.Abort()
				return
			}
			validApiKeys.Store(apiKey, struct{}{})
			return
		}

		// 4 发出请求, 验证 api_key
		u := config.C.Emby.Host + AuthUri
		var header http.Header
		if kType == Query {
			u = urls.AppendArgs(u, kName, apiKey)
		} else {
			header = make(http.Header)
			header.Set(kName, apiKey)
		}
		resp, err := https.Get(u).Header(header).Do()
		if err != nil {
			logs.Error("鉴权失败: %v", err)
			c.Abort()
			return
		}
		defer resp.Body.Close()
		bodyBytes, err := io.ReadAll(resp.Body)
		if err != nil {
			logs.Error("鉴权中间件读取源服务器响应失败: %v", err)
			bodyBytes = []byte(UnauthorizedResp)
		}
		respBody := strings.TrimSpace(string(bodyBytes))

		// 5 判断是否被源服务器拒绝
		if resp.StatusCode == http.StatusUnauthorized && respBody == UnauthorizedResp {
			c.String(http.StatusUnauthorized, "鉴权失败")
			c.Abort()
			return
		}

		// 6 校验通过, 加入信任集合
		validApiKeys.Store(apiKey, struct{}{})
	}
}

// JellyfinAuthHeader 构造 Jellyfin 推荐的鉴权请求头
//
// Jellyfin 12 默认禁用了 X-Emby-Token、X-Emby-Authorization、api_key 等旧式鉴权,
// 仅 Authorization: MediaBrowser Token="..." 与 ApiKey 参数在所有版本中可用
func JellyfinAuthHeader(apiKey string) http.Header {
	header := make(http.Header)
	header.Set(HeaderAuthName, `MediaBrowser Token="`+apiKey+`"`)
	return header
}

// ClientQueryApiKeyName 返回写入客户端播放链接中的 api_key 参数名
func ClientQueryApiKeyName() string {
	if config.C.Emby.IsJellyfin() {
		return QueryJellyfinApiKeyName
	}
	return QueryApiKeyName
}

// validateJellyfinApiKey 向 Jellyfin 校验 api_key, 只有源服务器明确返回成功时才视为有效
func validateJellyfinApiKey(apiKey string) bool {
	if strs.AnyEmpty(apiKey) {
		return false
	}
	resp, err := https.Get(config.C.Emby.Host + JellyfinAuthUri).Header(JellyfinAuthHeader(apiKey)).Do()
	if err != nil {
		logs.Error("鉴权失败: %v", err)
		return false
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, resp.Body)
	if !https.IsSuccessCode(resp.StatusCode) {
		logs.Warn("Jellyfin 拒绝了 api_key, status: %s", resp.Status)
		return false
	}
	return true
}

// getApiKey 获取请求中的 api_key 信息
func getApiKey(c *gin.Context) (keyType ApiKeyType, keyName string, apiKey string) {
	if config.C.Emby.IsJellyfin() {
		return getJellyfinApiKey(c)
	}

	if c == nil {
		return Query, "", ""
	}

	keyName = QueryApiKeyName
	keyType = Query
	apiKey = c.Query(keyName)
	if strs.AllNotEmpty(apiKey) {
		return
	}

	keyName = QueryTokenName
	apiKey = c.Query(keyName)
	if strs.AllNotEmpty(apiKey) {
		return
	}

	keyType = Header
	apiKey = c.GetHeader(keyName)
	if strs.AllNotEmpty(apiKey) {
		if AuthorizationTokenExtractReg.MatchString(apiKey) {
			keyType = Query
			keyName = QueryTokenName
			apiKey = AuthorizationTokenExtractReg.FindStringSubmatch(apiKey)[1]
		}
		return
	}

	keyName = HeaderAuthName
	apiKey = c.GetHeader(keyName)
	if strs.AllNotEmpty(apiKey) {
		if AuthorizationTokenExtractReg.MatchString(apiKey) {
			keyType = Query
			keyName = QueryTokenName
			apiKey = AuthorizationTokenExtractReg.FindStringSubmatch(apiKey)[1]
		}
		return
	}

	keyName = HeaderFullAuthName
	apiKey = c.GetHeader(keyName)
	if strs.AllNotEmpty(apiKey) {
		if AuthorizationTokenExtractReg.MatchString(apiKey) {
			keyType = Query
			keyName = QueryTokenName
			apiKey = AuthorizationTokenExtractReg.FindStringSubmatch(apiKey)[1]
		}
		return
	}

	return
}

// getJellyfinApiKey 按 Jellyfin 服务端的优先级获取请求中的 api_key
//
// 统一以 ApiKey 参数的形式返回, 后续透传给 Jellyfin 时可兼容所有版本
func getJellyfinApiKey(c *gin.Context) (ApiKeyType, string, string) {
	if c == nil {
		return Query, QueryJellyfinApiKeyName, ""
	}

	for _, name := range []string{HeaderAuthName, HeaderFullAuthName} {
		if match := AuthorizationTokenExtractReg.FindStringSubmatch(c.GetHeader(name)); match != nil {
			return Query, QueryJellyfinApiKeyName, match[1]
		}
	}

	for _, name := range []string{QueryTokenName, HeaderMediaBrowserTokenName} {
		if apiKey := c.GetHeader(name); strs.AllNotEmpty(apiKey) {
			return Query, QueryJellyfinApiKeyName, apiKey
		}
	}

	for _, name := range []string{QueryJellyfinApiKeyName, QueryApiKeyName} {
		if apiKey := c.Query(name); strs.AllNotEmpty(apiKey) {
			return Query, QueryJellyfinApiKeyName, apiKey
		}
	}

	return Query, QueryJellyfinApiKeyName, ""
}
