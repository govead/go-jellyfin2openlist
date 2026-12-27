# 交接文档

## 1. 项目概况

- 仓库：[chenyujie95/go-jellyfin2openlist](https://github.com/chenyujie95/go-jellyfin2openlist)，fork 自 [AmbitiousJun/go-emby2openlist](https://github.com/AmbitiousJun/go-emby2openlist) `v2.9.0`（`9b049b8`）
- 分支：`main` 为主分支；`feat/jellyfin-support` 是开发分支，内容与 `main` 相同，可删除
- 目标：Jellyfin（nyanmisaka/jellyfin 10.10.7）播放 115 网盘视频时，请求经本服务 302 到 OpenList 生成的 115 直链，视频流不经过 NAS，绕开 NAS 上行带宽限制
- 使用场景：群晖 amd64，CloudDrive2 挂载 115，Amane 刮削日本 AV 并把 NFO 和图片写回 115

## 2. 代码改动

通过 `emby.server-type: jellyfin` 开启，默认 `emby`，Emby 模式行为不变。

| 文件 | 改动 |
| --- | --- |
| `internal/config/emby.go` | 新增 `ServerType` 配置、`IsJellyfin()`、`ApiPrefix()`（Jellyfin 为空，Emby 为 `/emby`） |
| `internal/service/emby/auth.go` | Jellyfin token 读取顺序：`Authorization`/`X-Emby-Authorization` 中的 `Token="..."` → `X-Emby-Token`/`X-MediaBrowser-Token` → `ApiKey`/`api_key` 参数；转发时统一使用 `Authorization: MediaBrowser Token="..."` 和 `ApiKey` 参数；通过 `/System/Info` 校验 token，仅 2xx 视为有效 |
| `internal/constant/constant.go` | 新增 `Reg_ItemId`，兼容数字 id、32 位十六进制 id 和 GUID，用于用户条目和下载接口匹配 |
| `internal/service/emby/media.go` | 获取媒体路径与 PlaybackInfo 回源时使用 Jellyfin 鉴权头；`mediaSourceId` 忽略大小写匹配；字幕地址使用 Jellyfin 的 query key 名 |
| `internal/service/emby/playbackinfo.go` | Jellyfin 下 PlaybackInfo 使用客户端原始请求体、`application/json`。上游发送的字符串布尔值和 `text/plain` 会让 Jellyfin 返回 400/415，导致 Jellyfin Web 反复请求 PlaybackInfo |
| `internal/service/emby/playing.go` | 接口路径使用 `ApiPrefix()` |
| `internal/service/emby/custom_cssjs.go` | Jellyfin 下跳过 Emby Web 专用的 js/css 注入 |
| `internal/service/emby/auth_jellyfin_test.go` | token 提取、mediaSourceId 大小写、id 正则的单元测试 |
| `config-example.yml`、`README.md` | 新增 `server-type` 配置与 Jellyfin 说明；README 精简为本 fork 相关内容 |

## 3. 部署

部署文件在 `deploy/synology/`：

- `compose.yaml`：CloudDrive2、Amane、Jellyfin（`nyanmisaka/jellyfin:250503-amd64`）、OpenList、go-emby2openlist（从仓库源码构建）
- `.env.example`：OpenList 管理员密码、挂载目录、镜像版本、端口
- `config.example.yml`：go-emby2openlist 的 Jellyfin 配置示例
- `README.md`：部署步骤

数据流：

```text
115 <-> CloudDrive2 (/volume1/CloudNAS) <-> Amane 整理、写 NFO/图片
                                         -> Jellyfin 读取本地 NFO 建库
客户端 -> go-emby2openlist:8095 -> Jellyfin API
       -> 播放请求 307 -> OpenList (115 驱动) -> 302 -> 115 直链
```

部署要点：

- 群晖需要 root 开机任务 `mount --make-shared /volume1`，否则 CloudDrive2 挂载无法传到其他容器
- `emby.mount-path` 是 Jellyfin 容器内的 115 根路径，例如 `/CloudNAS/115open`
- `path.emby2openlist` 匹配的是去掉 `mount-path` 后的路径，例如 `/AV:/115/AV`
- `openlist.host` 和 OpenList 后台「站点地址」必须是播放设备能访问的地址，不能写容器名
- Jellyfin 关闭在线刮削和转码，元数据只读取 NFO；用户关闭转码和 remux 权限
- Amane 只刮削不会写文件，需要「整理落盘」或「批量整理」才会把 NFO 和图片写入 115。先手动确认结果，再开启自动整理
- Amane 的 CD2 webhook 地址是 `/api/webhooks/clouddrive`，请求头 `Authorization: Bearer <Amane API Token>`，需要 CloudDrive2 会员

## 4. 已完成的验证

- `go test ./internal/service/emby/`（Jellyfin 相关用例）通过
- `GOOS=linux GOARCH=amd64` 编译通过
- `deploy/synology/compose.yaml` 通过 `docker compose config` 校验；compose 中 5 个镜像均有 amd64 版本
- 在 macOS + Colima 上使用 `nyanmisaka/jellyfin:250503-arm64`、OpenList v4.2.10（本地存储模拟 115）、本服务搭建测试环境：
  - 管理员 27/27、普通用户 24/24 项检查通过；未修改的上游版本在同一环境下 11 项失败
  - 覆盖：经代理登录、PlaybackInfo 返回直接播放且去掉转码地址、`stream`/`stream.mp4`/`Download` 返回 307 到 OpenList、跟随跳转后文件 sha256 与原文件一致、Range 请求返回 206、`api_key`/`ApiKey`/`X-Emby-Token`/`Authorization` 四种鉴权方式、无效或缺失 token 返回 401、普通接口正常反代
  - Jellyfin Web 实际播放成功，代理日志出现 307 到 OpenList

测试环境已删除。复测时可按同样方式搭建：Jellyfin 媒体库和 OpenList 本地存储指向同一目录，配置 `mount-path` 与 `path.emby2openlist`，再用 curl 对 `/Videos/<itemId>/stream?Static=true&api_key=<token>` 检查是否返回 307 到 OpenList。

## 5. 未验证与已知风险

- 群晖 amd64 实机、真实 115 存储和 CloudDrive2 挂载未测试
- 只测试了 Jellyfin Web，未测试 Infuse、Findroid、Swiftfin、Jellyfin Android TV 等客户端
- Infuse 等客户端可能因 User-Agent 与 115 直链要求不一致而播放失败
- 阿里云盘转码预览 `video-preview` 未在 Jellyfin 下测试，建议关闭
- Amane 默认以 root 写入 CloudDrive2 挂载；改用群晖普通用户前需确认挂载目录权限
- Jellyfin 扫库读取 NFO 和图片仍经过 CloudDrive2，会产生 115 请求

## 6. 上游已有问题（非本次改动引入）

- 部分测试依赖 `config.yml` 或外网，直接运行 `go test ./...` 会失败
- `internal/service/emby/emby.go` 未通过 gofmt

## 7. 后续建议

1. 在群晖上按 `deploy/synology/README.md` 部署，先用少量视频验证整理、建库和 302 播放
2. 在常用客户端上测试直接播放、字幕和进度上报
3. 需要跟进上游新版本时，添加上游远程后合并：`git remote add upstream https://github.com/AmbitiousJun/go-emby2openlist.git && git fetch upstream --tags`
4. 视需要删除已合并的 `feat/jellyfin-support` 分支
