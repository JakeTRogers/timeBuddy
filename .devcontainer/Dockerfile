FROM ghcr.io/astral-sh/uv:0.13.11@sha256:1ea230654c80de5037be1cee4885211349a1cbae3606d4d69c9bd975783759e1 AS uv

FROM mcr.microsoft.com/devcontainers/go:1.27@sha256:74f45fc4c2abe0de9a9acdb4225ffb3e58e6b28f9af2e209afaa8920a3d3b623

USER root

RUN apt-get update \
    && apt-get install -y --no-install-recommends bc ca-certificates curl \
    && rm -rf /var/lib/apt/lists/*

COPY --from=uv /uv /uvx /usr/local/bin/

# Install outside /home/vscode so the tool survives the home volume mount.
RUN export UV_TOOL_DIR=/opt/uv/tools UV_TOOL_BIN_DIR=/usr/local/bin \
    && uv tool install commitizen \
    && uv tool install pre-commit

USER vscode
