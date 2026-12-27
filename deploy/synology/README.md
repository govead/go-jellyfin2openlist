# 群晖 amd64 部署 (115 + Amane + Jellyfin 302)

`compose.yaml` 一次启动 5 个服务:

| 服务 | 端口 | 作用 |
| --- | --- | --- |
| clouddrive2 | 19798 (host 网络) | 把 115 挂载到 `/volume1/CloudNAS` |
| amane | 8000 | 刮削日本 AV, 整理并把 NFO/图片写回 115 |
| jellyfin | 8096 | 读取本地 NFO 建库, 仅管理用 |
| openlist | 5244 | 115 驱动, 生成直链 |
| go-emby2openlist | 8095 / 8094 | Jellyfin 反代, 播放请求 302 到 115 直链 |

## 1. 准备

```sh
cd /volume1/docker
git clone -b feat/jellyfin-support <你的仓库地址> go-emby2openlist-jellyfin
cd go-emby2openlist-jellyfin/deploy/synology
cp .env.example .env
cp config.example.yml config.yml
mkdir -p /volume1/CloudNAS
```

控制面板 > 任务计划 > 新增 > 触发的任务 > 用户定义的脚本, 用户 `root`, 事件 `开机`:

```sh
mount --make-shared /volume1
```

保存后先手动运行一次, 否则 CloudDrive2 的挂载无法传递到宿主机和其他容器。

## 2. 启动

Container Manager > 项目 > 新增, 路径选 `deploy/synology`, 使用现有 `compose.yaml`; 或 SSH 执行:

```sh
sudo docker compose up -d --build
```

首次会在 NAS 上编译 go-emby2openlist 镜像, 需要能访问 npm 和 goproxy.cn。

## 3. 配置顺序

1. **CloudDrive2** `http://NAS:19798`: 添加 115, 挂载点选 `/CloudNAS`。宿主机应能看到 `/volume1/CloudNAS/115open/...`。
2. **OpenList** `http://NAS:5244` (admin / `.env` 中的密码): 添加 115 存储, 挂载路径 `/115`; 设置 > 站点 > 站点地址填客户端可访问的地址; 复制令牌到 `config.yml`。
3. **Amane** `http://NAS:8000`: 媒体库路径填 `/CloudNAS/115open/...` 下的目录。先手动刮削并「整理落盘」确认结果, 再开启自动整理。
4. **Jellyfin** `http://NAS:8096`: 媒体库指向 `/CloudNAS/115open/AV`, 元数据读取器只保留 NFO, 关闭在线刮削、缩略图/章节图提取和实时监控; 用户的转码、remux 权限关闭。
5. 修改 `config.yml` 中的 `mount-path`、`path.emby2openlist`、`openlist.host` 后, 执行 `sudo docker compose restart go-emby2openlist`。

客户端统一连接 `http://NAS:8095`。

## 注意

- `path.emby2openlist` 匹配的是去掉 `mount-path` 之后的路径。
- `openlist.host` 与 OpenList 站点地址必须能被播放设备访问, 外网播放时需要公网地址或内网穿透。
- 302 后视频流直接从 115 下载, 不占 NAS 上行; 但 Jellyfin 扫库读取 NFO/图片仍经过 CloudDrive2。
- Infuse 等客户端可能因 User-Agent 与 115 直链不一致而播放失败, 这种情况需要在 OpenList 115 存储中调整 UA 或换用其他客户端。
