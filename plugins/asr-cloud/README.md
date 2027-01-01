# asr-cloud

云端语音转写插件（MCP stdio）：调用 OpenAI 兼容的 `/audio/transcriptions` 接口，把录音文件转写为文字，提供 `audio.transcribe` 服务能力（工具 `asr.transcribe`）。

## 构建

```powershell
powershell -File build.ps1
```

在「扩展与插件 → 已装插件」中选择生成的 `asr-cloud-0.1.0.zip` 安装，并在「服务引擎」中设为默认语音转写引擎。

## 设置

| 键 | 必填 | 默认值 | 说明 |
| :--- | :--- | :--- | :--- |
| `base_url` | 否 | `https://api.siliconflow.cn/v1` | OpenAI 兼容端点；会自动补 `/audio/transcriptions` |
| `api_key` | 是 | 无（`secret`） | 只保存在本机加密配置中，不写日志 |
| `model` | 否 | `FunAudioLLM/SenseVoiceSmall` | 语音转写模型名 |

## 权限

- `process.exec`：启动本地 MCP 子进程
- `fs.read`：读取待转写的本地音频文件
- `net.http`：向配置的云端转写端点发送音频数据
