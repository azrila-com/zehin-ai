FROM ubuntu:24.04

ARG GO_VERSION=1.27.5
ARG NODE_MAJOR=26
ARG TARGETARCH

ENV DEBIAN_FRONTEND=noninteractive \
    LANG=C.UTF-8 \
    PLAYWRIGHT_BROWSERS_PATH=/opt/playwright \
    PATH=/usr/local/go/bin:/opt/cargo/bin:$PATH \
    RUSTUP_HOME=/opt/rustup \
    CARGO_HOME=/opt/cargo

RUN apt-get update \
    && apt-get install -y --no-install-recommends \
        ca-certificates curl wget gnupg sudo unzip zip xz-utils jq ripgrep fd-find tree less vim nano \
        git git-lfs openssh-client \
        build-essential pkg-config cmake clang \
        python3 python3-pip python3-venv python3-dev pipx \
        ruby-full \
        php-cli php-xml php-mbstring php-curl php-zip composer \
        default-jdk maven gradle \
        postgresql postgresql-contrib redis-server sqlite3 \
        iproute2 iputils-ping dnsutils netcat-openbsd procps psmisc \
    && rm -rf /var/lib/apt/lists/*

RUN install -m 0755 -d /etc/apt/keyrings \
    && curl -fsSL https://download.docker.com/linux/ubuntu/gpg -o /etc/apt/keyrings/docker.asc \
    && echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] https://download.docker.com/linux/ubuntu noble stable" > /etc/apt/sources.list.d/docker.list \
    && curl -fsSL https://deb.nodesource.com/setup_${NODE_MAJOR}.x | bash - \
    && apt-get install -y --no-install-recommends \
        docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin nodejs \
    && rm -rf /var/lib/apt/lists/* \
    && npm install --global pnpm yarn

RUN curl -fsSL "https://go.dev/dl/go${GO_VERSION}.linux-${TARGETARCH}.tar.gz" | tar -xz -C /usr/local \
    && curl -fsSL https://sh.rustup.rs | sh -s -- -y --profile minimal --no-modify-path \
    && chmod -R a+rwX /opt/rustup /opt/cargo

RUN npx --yes playwright install --with-deps chromium \
    && chmod -R a+rX /opt/playwright \
    && rm -rf /var/lib/apt/lists/* /root/.npm

RUN userdel --remove ubuntu \
    && useradd --uid 1000 --create-home --shell /bin/bash --groups docker,sudo zehin \
    && echo "zehin ALL=(ALL) NOPASSWD:ALL" > /etc/sudoers.d/zehin \
    && install -d -o zehin -g zehin /work

COPY --chmod=0755 zehin-docker /usr/local/bin/zehin-docker

WORKDIR /work
CMD ["sleep", "infinity"]
