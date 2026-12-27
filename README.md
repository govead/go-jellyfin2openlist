<div align="center">
  <img height="150px" src="./assets/logo.png"></img>
</div>

<h1 align="center">go-jellyfin2openlist</h1>

<div align="center">
  <a href="https://github.com/AmbitiousJun/go-emby2openlist/tree/v2.9.0"><img src="https://img.shields.io/badge/upstream-go--emby2openlist%20v2.9.0-blue"></img></a>
  <img src="https://img.shields.io/github/stars/chenyujie95/go-jellyfin2openlist"></img>
  <img src="https://img.shields.io/github/license/chenyujie95/go-jellyfin2openlist"></img>
</div>

<div align="center">
  Go 语言编写的 Emby / Jellyfin + OpenList 网盘直链反向代理服务，fork 自 <a href="https://github.com/AmbitiousJun/go-emby2openlist">AmbitiousJun/go-emby2openlist</a>。
</div>

## 本 fork 的改动

基于上游 `v2.9.0`，主要改动：

- 新增 Jellyfin 支持，配置 `emby.server-type: jellyfin` 即可启用，详见[使用说明 Jellyfin](#使用说明-jellyfin)
- 新增群晖 amd64 一体化部署示例：CloudDrive2 挂载 115，Amane 刮削并把 NFO 写回 115，Jellyfin 读取本地元数据，播放时 302 到 115 直链，详见 [deploy/synology](./deploy/synology/README.md)
- Emby 模式行为与上游保持一致

其他功能和配置说明见上游文档 [AmbitiousJun/go-emby2openlist](https://github.com/AmbitiousJun/go-emby2openlist/tree/v2.9.0)。

## 使用说明 Jellyfin

在 `config.yml` 中将 `emby.server-type` 设为 `jellyfin`，`emby.host` 填写 Jellyfin 的访问地址，其余配置与 Emby 相同：

```yaml
emby:
  host: http://192.168.0.109:8096
  server-type: jellyfin
```

Jellyfin 模式下的差异：

- 鉴权：按 Jellyfin 的优先级读取客户端 token（`Authorization` 请求头、`X-Emby-Token`、`X-MediaBrowser-Token`、`ApiKey`、`api_key`），统一以 `Authorization: MediaBrowser Token="..."` 和 `ApiKey` 参数透传给 Jellyfin，并通过 `/System/Info` 校验 token，兼容关闭旧式鉴权的 Jellyfin 12
- 接口路径：不再使用 `/emby` 前缀
- 媒体 id：识别 Jellyfin 的 32 位十六进制 id，下载策略 `emby.download-strategy` 对 Jellyfin 同样生效
- 不注入 `custom-js`、`custom-css`，这两个目录中的脚本是为 Emby Web 编写的
- 阿里云盘转码预览 (`video-preview`) 未在 Jellyfin 下测试，建议保持关闭

已测试：nyanmisaka/jellyfin 10.10.7 + OpenList v4.2.10，Jellyfin Web 与多种鉴权方式的直接播放、下载请求均返回 307 到 OpenList 直链，Jellyfin Web 可正常播放。Jellyfin 服务端需要关闭转码或客户端使用直接播放，否则转码流仍会经过 Jellyfin。

注意：直链由 OpenList 根据 `openlist.host` 与其后台的「站点地址」生成，客户端必须能访问到这个地址，不能填写只在 Docker 网络内可用的容器名。

## 部署

上游官方 Docker 镜像 `ambitiousjun/go-emby2openlist` 不包含以上改动，使用 Jellyfin 需要通过源码构建。

群晖 amd64 + 115 + Amane 的完整部署见 [deploy/synology](./deploy/synology/README.md)。只部署本服务时：

```shell
git clone --depth 1 https://github.com/chenyujie95/go-jellyfin2openlist.git
cd go-jellyfin2openlist
cp config-example.yml config.yml
# 修改 config.yml: emby.server-type 设为 jellyfin, 配置 emby.host、openlist.host、openlist.token、path.emby2openlist
docker compose up -d --build
```

客户端连接服务器 ip + 端口 `8095`。修改 `config.yml` 后执行 `docker compose restart` 生效。
