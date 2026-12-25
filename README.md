# Doona for LuCI

> Parent: 无
> Audience: developer — 维护 OpenWrt 管理界面的开发者和管理员
> Genre: manual — 构建、安装和验证 Doona 登录入口
> Persistence: durable — 随软件长期维护
> Describes: current — 描述本仓库实现
> Visibility: public — 不依赖特定部署环境
> Maintain: living — 接口和安装步骤变化时更新

登录 LuCI 后，在「服务 → Doona」点击「Open Doona」，用当前管理员身份打开 Honk 的内嵌面板。无需在浏览器中配置 Honk 的 API 密钥，也不修改 `luci-app-honk` 或其共享库。

本仓库按[自定义强互惠许可](LICENSE)公开源码，不是标准 GPL 或 OSI 开源项目。许可排除 Anthropic 及代表其行事的主体，分发与修改版网络服务的源码提供义务分别见第 4、5 节。

## 适用条件

- OpenWrt 或 ImmortalWrt 使用 `procd`、`rpcd`、`ucode` 和 LuCI。安装 `luci-app-honk`，LuCI 登录身份为 `root`，具有 `honk` 的 UCI 写权限。
- 通过可信管理网络用同一个私有 IPv4 地址访问 LuCI 和 Doona。LuCI 使用 HTTP 80 和 `sysauth_http`，网关使用 HTTP 9527。HTTP 不加密，不要把入口暴露在公网或不可信网络。本版不适用于强制 HTTPS、域名或 IPv6 管理入口。
- Honk 包含内嵌 Doona 和原生 API。配置示例对应 [Honk v0.1.0-beta.8](https://github.com/daeuniverse/honk/tree/v0.1.0-beta.8)。本项目不包含 Honk、Doona 或固件二进制。

## 构建和安装

在开发机的 POSIX shell 中使用 Go 1.23 或更新版本。下例构建 x86-64 目标。其他 CPU 需按目标硬件设置 `GOARCH`。

```sh
go test ./...
go vet ./...
mkdir -p build
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags='-s -w' -o build/doona-luci .
chmod 755 build/doona-luci openwrt/etc/init.d/doona-luci
```

先保存设备现有 Honk 配置和同名文件。将环境变量 `ROUTER` 设为路由器的 SSH 目标，在项目根目录运行：

```sh
: "${ROUTER:?Set ROUTER to your SSH destination}"
scp -O build/doona-luci "$ROUTER:/usr/sbin/doona-luci.new"
tar -C openwrt -cf - . | ssh "$ROUTER" 'tar -xf - -C /'
ssh "$ROUTER" 'chmod 755 /usr/sbin/doona-luci.new /etc/init.d/doona-luci && mv /usr/sbin/doona-luci.new /usr/sbin/doona-luci'
```

`openwrt/` 只包含本项目的服务、权限检查、独立菜单和视图。请在安装前核对目标路径，尤其是自行维护的同名文件。

## 配置 Honk

在路由器上生成仅管理员可读的随机密钥。已有密钥时复用，不要覆盖。需要 `hexdump`。

```sh
(
    set -eC
    umask 077
    hexdump -n 32 -v -e '1/1 "%02x"' /dev/urandom > /etc/doona-luci.key
    test "$(wc -c < /etc/doona-luci.key)" -eq 64
)
```

编辑实际使用的 `.dae` 文件，将以下设置合并进现有 `experimental` 块。将示例中的 `TOKEN_FROM_KEY_FILE` 替换为设备上 `/etc/doona-luci.key` 的 64 位十六进制内容。仅在设备上处理，保护配置文件权限，不要将配置或密钥提交到仓库。

```text
experimental {
    native_api {
        enabled: true
        listen: '127.0.0.1:19527'
        secret: 'TOKEN_FROM_KEY_FILE'
        ui: 'embedded'
    }
}
```

移除原生接口的 `password_auth: true`，不要启用匿名访问。只有需要面板写入配置时才启用 `config_write: true`。保持原有 DNS、路由和节点配置。监听与认证变更需要重启 Honk，会短暂中断依赖它的连接。

在设备上执行：

```sh
/etc/init.d/honk restart
/etc/init.d/doona-luci enable
/etc/init.d/doona-luci restart
rm -f /tmp/luci-indexcache*
/etc/init.d/doona-luci status
```

## 验收与排错

1. 在未登录的浏览器打开路由器的 HTTP 9527 端口，应跳转到 LuCI。未登录直接请求 `/api/v1/flows` 应返回 `401`。
2. 登录 LuCI，进入「服务 → Doona」并打开面板。确认仪表盘显示实时数据，且原生 API 只监听回环地址。入口是新增菜单，不是原厂 Honk 插件的回环提示。
3. 退出 LuCI，刷新 Doona，应回到 LuCI 登录页。网关逐次检查请求，并约每 4 秒复核长连接。已有页面可能保留旧画面，不能据此判断权限。

- 菜单未出现：核对 `luci-app-honk` ACL、菜单文件与 LuCI 缓存，重新登录。
- 连接被拒：用 `logread -e doona-luci` 检查 `lan` 是否有私有 IPv4、9527 是否被占用、密钥文件是否禁止组和其他用户读取。网关重启会清空内存中的授权，重新打开入口即可。
- 出现 `401` 或 `403`：确认浏览器以同一 IP 访问两个端口、LuCI 身份有权限、两端密钥一致。写请求只接受面板自身的 Origin。
- 出现 `502`：确认 Honk 已在 `127.0.0.1:19527` 启动，及设备本机可连接该地址。

## 卸载

停止并禁用 `/etc/init.d/doona-luci`，再恢复原有的 Honk 监听与认证设置并重启 Honk。不要直接把无认证的后端开放到 LAN。移除 `/usr/sbin/doona-luci` 和 `openwrt/` 对应的四个文件，清除 LuCI 菜单缓存。确认没有其他服务引用密钥后再移除密钥文件。
