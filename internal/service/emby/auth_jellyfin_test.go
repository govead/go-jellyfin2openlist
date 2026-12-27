package emby

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"testing"

	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/config"
	"github.com/AmbitiousJun/go-emby2openlist/v2/internal/constant"

	"github.com/gin-gonic/gin"
)

func newTestContext(target string, header http.Header) *gin.Context {
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest(http.MethodGet, target, nil)
	for key, values := range header {
		c.Request.Header[key] = values
	}
	return c
}

func TestGetJellyfinApiKey(t *testing.T) {
	config.C = &config.Config{Emby: &config.Emby{ServerType: config.ServerTypeJellyfin}}
	defer func() { config.C = nil }()

	tests := []struct {
		name   string
		target string
		header http.Header
		want   string
	}{
		{name: "authorization header", target: "/Items/x/PlaybackInfo", header: http.Header{"Authorization": {`MediaBrowser Client="Jellyfin Web", Token="tok-auth"`}}, want: "tok-auth"},
		{name: "legacy emby authorization header", target: "/Items/x/PlaybackInfo", header: http.Header{"X-Emby-Authorization": {`MediaBrowser Token="tok-legacy"`}}, want: "tok-legacy"},
		{name: "x-emby-token header", target: "/Videos/x/stream", header: http.Header{"X-Emby-Token": {"tok-header"}}, want: "tok-header"},
		{name: "x-mediabrowser-token header", target: "/Videos/x/stream", header: http.Header{"X-Mediabrowser-Token": {"tok-mb"}}, want: "tok-mb"},
		{name: "ApiKey query", target: "/Videos/x/stream?ApiKey=tok-query", want: "tok-query"},
		{name: "api_key query", target: "/Videos/x/stream?api_key=tok-legacy-query", want: "tok-legacy-query"},
		{name: "header wins over query", target: "/Videos/x/stream?api_key=tok-query", header: http.Header{"Authorization": {`MediaBrowser Token="tok-auth"`}}, want: "tok-auth"},
		{name: "missing", target: "/Videos/x/stream", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kType, kName, apiKey := getApiKey(newTestContext(tt.target, tt.header))
			if kType != Query || kName != QueryJellyfinApiKeyName {
				t.Fatalf("got key type %q name %q, want %q %q", kType, kName, Query, QueryJellyfinApiKeyName)
			}
			if apiKey != tt.want {
				t.Fatalf("got api key %q, want %q", apiKey, tt.want)
			}
		})
	}
}

func TestGetRequestMediaSourceIdCaseInsensitive(t *testing.T) {
	c := newTestContext("/Videos/x/stream.mp4?Static=true&mediaSourceId=abc", nil)
	if got := getRequestMediaSourceId(c); got != "abc" {
		t.Fatalf("got %q, want %q", got, "abc")
	}
}

func TestItemIdRoutes(t *testing.T) {
	userItems := regexp.MustCompile(constant.Reg_UserItems)
	download := regexp.MustCompile(constant.Reg_ItemDownload)

	matches := []struct {
		reg  *regexp.Regexp
		uri  string
		want bool
	}{
		{userItems, "/emby/Users/607606506bab49829edc8e45873f374f/Items/2008", true},
		{userItems, "/Users/607606506bab49829edc8e45873f374f/Items/0d1c8e0b9e8a4b1f8a3f2b1c4d5e6f70?Fields=x", true},
		{userItems, "/Users/607606506bab49829edc8e45873f374f/Items/Latest", false},
		{userItems, "/Users/607606506bab49829edc8e45873f374f/Items/Resume", false},
		{download, "/Items/2008/Download?api_key=x", true},
		{download, "/Items/0d1c8e0b-9e8a-4b1f-8a3f-2b1c4d5e6f70/Download", true},
		{download, "/Items/0d1c8e0b9e8a4b1f8a3f2b1c4d5e6f70/Download?ApiKey=x", true},
	}
	for _, m := range matches {
		if got := m.reg.MatchString(m.uri); got != m.want {
			t.Errorf("%s match %q = %v, want %v", m.reg, m.uri, got, m.want)
		}
	}
}
