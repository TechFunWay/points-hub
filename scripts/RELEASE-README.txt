这是 积分管家（points-hub）的发行目录。每个文件是什么、哪个能装飞牛：

  techfunway-points-hub-v<版本>-windows-amd64.zip        Windows：解压后跑「启动.bat」，或命令行 points-hub start
  techfunway-points-hub-v<版本>-macos-<架构>.tar.gz      macOS：解压后 ./points-hub start（这是网页服务，不是双击运行的程序）
  techfunway-points-hub-v<版本>-linux-<架构>.tar.gz      Linux：解压后 ./points-hub start
  techfunway-points-hub_v<版本>_x86.fpk / _arm64.fpk      飞牛 fnOS 应用中心安装包：只有 .fpk 能装飞牛
  techfunway-points-hub-v<版本>-docker-multiarch.oci.tar  Docker 镜像归档：不是飞牛包，别导入应用中心
  docker-compose.v<版本>.yml                         Docker 编排，钉死本版本（推荐）
  docker-compose.latest.yml                          Docker 编排，跟随最新版
  CHANGELOG.md                                       本版本更新日志
  SHA256SUMS                                         校验和：shasum -a 256 -c SHA256SUMS

第一次用请先跑交互式 setup（逐项确认端口与数据目录），或直接看 README 的「安装与使用（零基础照着做）」。
