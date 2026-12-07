# Embedding adapter

Set `OCTO_EMBEDDING_UPSTREAM` to the full HTTPS URL of the deployment's
multimodal embedding endpoint before starting `python embedding-adapter.py`.
The variable is required: missing, malformed, non-HTTPS, credential-bearing,
or fragment-bearing URLs cause startup to fail. Configure the real endpoint
outside the source tree; do not put credentials in the URL. The adapter does
not follow upstream redirects.

The adapter listens on port 8090. `POST /v1/embeddings` requires a Bearer
credential, which is forwarded to the configured upstream. It accepts model
`qwen3-vl-embedding` with either `input` as a string or a batch of up to 64
non-empty strings, one user message whose content consists of text parts, or
a batch of independent single-user-message conversations in that format.
Input batches are forwarded in groups of ten; returned vectors must have 2560
dimensions. `GET /health` provides a health check.

`sandbox-limit.py` is the admission plugin for the dedicated Octo sandbox VM.
It limits that VM's Docker daemon to four running containers and must not be
installed on the production application's Docker daemon. Size the isolated VM
for its sandbox limits before installing it.

`release-clean.sh` removes what releases and rehearsals leave on a deployment
host: build cache above a ceiling, stopped containers outside the production
project, superseded image tags, unused volumes, expired work directories and
old temporary files. Run it without `--apply` first; that only prints what
would go. It never touches anything a running container, the production
Compose project or a systemd unit refers to, and it keeps the newest releases
and the newest tags of each image repository. Its configuration (project name,
work root, keep patterns, retention days) belongs to the environment, not to
the repository; the release procedure and the runbook say where it lives and
when to run it. `test-release-clean.sh` runs the script against a fake Docker
and a fake work root, including the rule that a second run removes nothing.

Run the offline tests from this directory:

```text
python -B -m unittest -v test_embedding_adapter
python -B -m unittest -v test_sandbox_limit
bash test-release-clean.sh
```

Tests use a loopback adapter server and mocked upstream responses; they do not
contact the configured upstream.
