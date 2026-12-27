# ThingsPanel Open-Meteo 气象连接器

[在 ThingsPanel 资源中心查看Open-Meteo 当前天气的接入说明](https://r.thingspanel.cn/marketplace/plugins/device/open-meteo)

将 Open-Meteo Forecast API 的当前天气只读接入 ThingsPanel。首版一个接入点对应一个经纬度位置，支持发现和周期采集。无需 API 密钥，不提供写入、控制或预报时间序列设备。

## 配置

接入点需要填写纬度和经度。`source_id` 用于区分并稳定标识接入点。位置名称用于发现列表显示。时区默认为 UTC。默认 API 地址为 `https://api.open-meteo.com/v1/forecast`，请求超时默认为 5000 毫秒，允许范围为 250 至 30000 毫秒。

`endpoint` 可用于部署方提供的兼容 HTTPS API。生产构建拒绝 HTTP 地址。仅通过 `-tags tpsim` 显式构建时允许 HTTP，以便连接本地验收模拟器。不要在生产中启用该标签。

## 设备与数据

Discover 会先请求并校验一次当前天气，成功后返回稳定的坐标设备编号，例如 `weather-39p9000-116p4000`。Collect 返回温度、相对湿度、体感温度、昼夜标记、降水/雨/阵雨/降雪、天气代码、云量、海平面与地表气压、风速/风向/阵风、观测时间、坐标和 API 返回的单位字段。无效坐标、超时、非 200 响应、错误 JSON、缺失字段或非数值数据均报错，不合成天气读数。

运行时通过 ThingsPanel 已授权的插件身份处理服务配置、设备绑定和遥测发布。气象 API 本身为公开只读请求，不需要或保存 API 凭据。插件只在本机运行时配置中保留 ThingsPanel 下发的接入令牌，代码不记录令牌。

## 本地验证

普通测试使用本地 HTTPS 测试服务：

```sh
GOMAXPROCS=2 go test ./...
```

`tpsim` 构建标签用于本目录 HTTP 模拟器验收：

```sh
python3 live/sim.py
# 在另一个终端中构建或测试 tpsim 变体
GOMAXPROCS=2 go test -tags tpsim ./...
```

容器验收时，将模拟器和插件放进同一 Docker 网络，并把服务别名设为 `sim-open-meteo`。`live/case.json` 给出地址、设备编号、数值预期和模拟边界。模拟器监听 `0.0.0.0:8080`，只返回固定样例值，不连接真实气象服务。

## 许可

GPL-3.0-only，见 [LICENSE](LICENSE) 和 [NOTICE](NOTICE)。参考项目和上游路径可见 NOTICE。未对上游实现逐行比对。
