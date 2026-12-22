# 洪浪官网的广州服务

仓库根目录是 GitHub Pages 静态备份。广州版本在返回 HTML 时追加站内统计脚本，GitHub Pages 不接收数据。请勿将凭证、统计数据或服务端二进制放入仓库。

## 服务边界

- 生产入口由 infra-edge 管理。仅 honglang.online 和 www.honglang.online 两个域名，www 统一跳到主站。ACME HTTP 验证路径由网关单独处理。
- Docker 外部网络 honglang-web-network。网关使用 Docker DNS 连接 honglang-web-prod:8080，不在主机上发布端口。服务以 UID 65532 写入独立卷 /data。
- GET / 与站内图文为公开内容。前台向同源 POST /_measure 发送白名单分类，每天汇总。官网不提供报表或管理员登录。JXC 服务通过只读挂载读取 /opt/honglang-web/data/aggregate.json，沿用 JXC 登录与授权。/_health 仅供内网。网关需限制上报请求频率，转发时无需提供访客 IP。
- 统计按北京时间保存 365 个日历日，开始新一天时删除过期日。页面只在本地记录最近访问日期和统计开关，不分配访客编号。实际访客数可能受浏览器、隐私设置、跨设备、机器人等影响。

## 发布和验收

在本目录运行 CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o /path/to/release/hl-server . 。构建上下文仅含编译结果、Dockerfile、compose.yml 与 site 子目录，后者只含根目录官网静态文件及 assets。先在目标机准备独立持久化目录，确认服务网络存在，在发布目录使用 VERSION 指定镜像版本并运行 docker compose up -d --build。网关只做关联网络、站点路由和语法通过后的热重载。保留上一版发布目录用于回退。

内网 GET /_health 应返回 ready，首页包含 /metrics.js，匿名访问 /insights/report 返回 404。正式域名通过 HTTPS 验证首页、旧链接、站内统计与微信咨询，确认未影响其他站点。正式统计不注入演示数据。
