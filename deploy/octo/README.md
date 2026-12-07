# Octo 部署辅助组件（Embedding 适配器与沙箱准入）

## Embedding 适配器（`embedding-adapter.py`）

启动 `python embedding-adapter.py` 前必须设置 `OCTO_EMBEDDING_UPSTREAM`（多模态 embedding 上游的完整 HTTPS URL）。该变量缺失、格式非法、非 HTTPS、携带凭据或含 fragment 时服务拒绝启动；真实端点配置在仓库之外，适配器不跟随上游重定向。

- 默认监听 `:8090`（`GET /health` 健康检查）。
- `POST /v1/embeddings` 要求提供 Bearer 凭据并转发给上游；接受模型 `qwen3-vl-embedding`，支持单条字符串、最多 64 条非空字符串批量、单轮文本 `user` 消息或批量独立单轮对话。
- 输入按每组 10 条分批转发，要求返回向量维度为 2560。

## 沙箱准入限制（`sandbox-limit.py`）

`sandbox-limit.py` 是专用于独立 Octo 沙箱虚拟机的 Docker 准入插件，将该虚拟机同时运行的容器数限制为 4 个。禁止安装在生产应用宿主机守护进程上；部署前先按沙箱单容器配额规划隔离虚拟机容量。

## 离线测试

在本目录运行以下命令（均使用本地回环与模拟对象，不访问真实上游或生产容器）：

```text
python -B -m unittest -v test_embedding_adapter
python -B -m unittest -v test_sandbox_limit
```
