ClassOrbit 智创课堂 · Windows 版
================================

系统要求：Windows 10 / 11（64 位），无需安装任何运行环境。

一、启动
  1. 将整个文件夹解压到固定位置（例如 D:\ClassOrbit），不要直接在压缩包里运行。
  2. 双击 ClassOrbit.exe。窗口会显示“教师电脑访问”和“学生访问地址”。
  3. 学生在同一局域网内用浏览器打开窗口中显示的学生访问地址即可。
  4. 关闭黑色窗口即停止服务。

  首次运行若出现“Windows 已保护你的电脑”，点“更多信息”→“仍要运行”。
  若出现防火墙提示，请勾选允许访问；学生仍无法打开时，双击 allow-firewall.bat
  （需要管理员确认），它只为 ClassOrbit.exe 放行入站连接。

二、从 Docker 版迁移数据
  方式 A（推荐，无需停机）：在原 Docker 版后台“系统设置 → 数据备份与恢复”点“下载”，
         得到 classorbit-backup-*.db。
  方式 B：在服务器上运行项目中的 scripts/export-docker-data.sh，得到导出文件夹。
  然后先关闭 ClassOrbit.exe，把 .db 文件或导出文件夹拖到 import-data.bat 上，
  看到“导入完成”后再启动 ClassOrbit.exe，使用原教师账号登录。
  原有数据不会被删除，会移到 data\backups\before-import-时间 文件夹。

三、数据与备份
  所有数据保存在 data 文件夹（数据库 classorbit.db）。程序每天自动备份到 data\backups。
  双击 export-data.bat 可随时导出一份一致性备份（服务运行中也可以）。
  不要在服务运行时直接复制 classorbit.db 文件。

四、升级
  关闭 ClassOrbit.exe，用新版本的文件覆盖本文件夹（保留 data 文件夹与 classorbit.env），
  再启动即可；数据库结构升级前会自动在 data\backups 生成回退副本。

五、配置
  用记事本编辑 classorbit.env，保存后重新启动 ClassOrbit.exe 生效：
    PORT=8080          访问端口；提示“端口已被占用”时改成 8090 等其他数字
    LAN_ACCESS=true    允许学生通过局域网访问；false 为仅本机
    OPEN_BROWSER=true  启动后自动打开浏览器
    CHAT_ENABLED=false 课堂聊天开关
  修改端口后学生地址随之变化，以窗口中显示的“学生访问地址”为准；
  如已运行过 allow-firewall.bat，它按程序放行，改端口后无需重新运行。
