# The model is part of the image, so a new pod does not depend on Hugging Face.
FROM ghcr.io/ggml-org/llama.cpp:server-b13719@sha256:39d531ef01cf30b251ab62fcab590bd8476e8a47f03f371ac6b0830859759365
# Security updates since that image was made. Pebble is a tool that is not used here.
RUN apt-get update && apt-get upgrade -y && rm -rf /var/lib/apt/lists/* /usr/bin/pebble
ADD --chmod=444 --checksum=sha256:06507c7b42688469c4e7298b0a1e16deff06caf291cf0a5b278c308249c3e439 \
  https://huggingface.co/Qwen/Qwen3-Embedding-0.6B-GGUF/resolve/370f27d7550e0def9b39c1f16d3fbaa13aa67728/Qwen3-Embedding-0.6B-Q8_0.gguf \
  /model.gguf
USER 65532:65532
EXPOSE 8080
ENTRYPOINT ["/app/llama-server", "--model", "/model.gguf", "--embedding", "--pooling", "last", "--host", "0.0.0.0", "--port", "8080"]
# Room for one search query at a time. Queries have at most 2,000 bytes.
CMD ["--ctx-size", "2048", "--batch-size", "2048", "--ubatch-size", "2048", "--parallel", "1"]
