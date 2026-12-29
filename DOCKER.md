# 云台 IPTV Docker 部署

适用于装有 Docker 和 Compose v2 的 Linux NAS（AMD64 或 ARM64）。使用与飞牛原生包相同的源码，镜像内含 FFmpeg 和 HTTPS 根证书。首次构建需联网拉取 Go、Debian 基础镜像及系统软件包。无需在 NAS 安装 Go 或 fnpack。仅使用有权收看的节目。

## 推荐方式 · Bridge

在 NAS 上解压构建包或进入项目根目录，确认能看到 Dockerfile、compose.yaml 和 src。新建 `.env` 文件，可参考 `.env.example`。例如 NAS 地址为 192.168.1.100，已安装飞牛原生版时可用不同端口。

```dotenv
LAN_IP=192.168.1.100
TV_PORT=18788
```

将 LAN_IP 改为 NAS 实际持有的私有 IPv4 地址，建议固定该地址。TV_PORT 可省略，默认 18787。然后执行

```sh
docker compose config
docker compose up -d --build
docker compose logs --tail=30 yuntaitv
```

1. 用浏览器访问 NAS 的 IP 和上述端口，例如 `http://192.168.1.100:18788`。
2. 从容器最近一次启动日志的 `Setup code` 行复制初始化码，设置并确认管理密码（8–128 字节）。初始化码仅在本次进程首次设密前有效，重启后如未完成初始化请重新查看。请勿分享日志中的初始化码。
3. 登录后导入有权使用的播放列表，检测并保存到频道库。检查订阅地址、下载的 M3U 内代理线路、节目单和台标均使用 NAS 地址。在电视上刷新订阅并试播。

Compose 将 LAN_IP 和 TV_PORT 组合为 `BASE_URL`。该地址覆盖自动检测、保存的网卡设置及临时导出地址，不写入应用数据。调整地址后再次运行 `docker compose up -d` 并刷新电视订阅。自行配置容器时，Bridge 模式请显式传入 `BASE_URL=http://192.168.1.100:18788`，将宿主机 18788 映射到容器 18787。支持 HTTP 或 HTTPS 的私有 IPv4 根地址，不支持域名、子路径和查询参数。HTTPS 需要自行配置终止 TLS 的内网反向代理。

## Linux Host 模式

单独使用下方文件，直接监听主机网络上的所有 IPv4 接口。无需 LAN_IP，端口用 TV_PORT 设置。多网卡时在「设置中心 → 订阅与网络」选择电视能访问的网卡。后续命令也要带同一个 `-f compose.host.yaml`。

```sh
docker compose -f compose.host.yaml up -d --build
docker compose -f compose.host.yaml logs --tail=30 yuntaitv
```

两种模式选一种。同一目录切换模式时先用原配置执行 `down`，保留相同的 Compose 项目名和数据卷。后台、免登录播放和订阅接口共用端口，仅供可信局域网使用，请勿映射到公网。

## 数据、升级和密码重置

- 默认命名卷 `tv-data` 挂载至 `/data`，包含凭据、频道库、订阅、上传原件、台标和缓存。容器以 UID/GID 10001 运行。自行绑定宿主机目录时请确保该用户能读写目录和已有文件。每份数据只运行一个实例。
- 原生版和 Docker 版可用不同端口和独立数据并存。迁移时先停止原服务，完整备份后将同版本数据目录的副本放到容器数据目录并检查权限。保留 credential.json 就能用原密码登录。请勿直接挂载飞牛正在使用的目录。仅导出设置 JSON 无法迁移全部频道和凭据。
- 升级前先停止服务，备份完整卷及 `.env`。在原目录更新源码和构建文件，保持 Compose 项目名不变，再执行 `docker compose up -d --build`。回退时恢复配套的旧代码和备份数据。不要使用 `down -v`，它会删除数据卷。
- 忘记密码可在 NAS 的 Bash 终端执行以下操作。仅当重置成功后启动服务。

```bash
docker compose stop yuntaitv
read -rs -p '新管理密码（8–128 字节） ' password
printf '%s' "$password" | docker compose run --rm --no-deps -T yuntaitv -set-password && docker compose start yuntaitv
unset password
```

## 双架构交付

普通 Compose 构建自动选择当前机器架构。也可使用已支持两个目标架构的 Buildx 构建器，分别生成可用 `docker load` 导入的镜像归档。跨架构执行 Debian 软件包安装需要对应原生节点或模拟支持。

```sh
for arch in amd64 arm64; do
  docker buildx build --platform "linux/$arch" -t yuntaitv:local \
    --output "type=docker,dest=yuntaitv-$arch.tar" . || exit 1
done
```

离线 NAS 导入对应架构的归档后，在配置好 `.env` 的同一项目目录使用 `docker compose up -d --no-build`。无需推送到镜像仓库。
