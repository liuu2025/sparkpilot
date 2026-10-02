FROM golang:1.26-bookworm

ARG NODE_VERSION=24.11.1
ARG PLAYWRIGHT_VERSION=1.57.0
ENV TZ=Asia/Shanghai \
    DISPLAY=:99 \
    GOPROXY=https://goproxy.cn,direct \
    PLAYWRIGHT_BROWSERS_PATH=/ms-playwright \
    PLAYWRIGHT_DRIVER_PATH=/ms-playwright-go/1.57.0 \
    PATH=/opt/node/bin:/usr/local/go/bin:/go/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin

RUN sed -i 's|http://deb.debian.org|https://mirrors.ustc.edu.cn|g' /etc/apt/sources.list.d/debian.sources && \
    printf 'Acquire::Retries "5";\n' > /etc/apt/apt.conf.d/80-retries && \
    apt-get update && \
    apt-get install -y --no-install-recommends ca-certificates curl xz-utils \
      fonts-noto-cjk novnc tzdata tini websockify x11vnc xvfb x11-utils sqlite3 && \
    rm -rf /var/lib/apt/lists/*

RUN mkdir -p /opt/node && \
    curl -fsSL --retry 5 "https://nodejs.org/dist/v${NODE_VERSION}/node-v${NODE_VERSION}-linux-x64.tar.xz" -o /tmp/node.tar.xz && \
    curl -fsSL --retry 5 "https://nodejs.org/dist/v${NODE_VERSION}/SHASUMS256.txt" -o /tmp/SHASUMS256.txt && \
    cd /tmp && grep " node-v${NODE_VERSION}-linux-x64.tar.xz$" SHASUMS256.txt | sed 's|node-v[^ ]*|node.tar.xz|' | sha256sum -c - && \
    tar -xJf /tmp/node.tar.xz -C /opt/node --strip-components=1 && \
    rm /tmp/node.tar.xz /tmp/SHASUMS256.txt

RUN mkdir -p "${PLAYWRIGHT_DRIVER_PATH}" && \
    npm install --prefix "${PLAYWRIGHT_DRIVER_PATH}" --omit=dev --no-audit --no-fund "playwright-core@${PLAYWRIGHT_VERSION}" && \
    ln -s node_modules/playwright-core "${PLAYWRIGHT_DRIVER_PATH}/package" && \
    ln -s /opt/node/bin/node "${PLAYWRIGHT_DRIVER_PATH}/node" && \
    node "${PLAYWRIGHT_DRIVER_PATH}/package/cli.js" install --with-deps chromium && \
    rm -rf /var/lib/apt/lists/* /root/.npm

COPY docker/block-external-protocols.json /etc/chromium/policies/managed/block-external-protocols.json
RUN mkdir -p /etc/opt/chrome/policies/managed /etc/opt/chrome_for_testing/policies/managed /data /workspace && \
    cp /etc/chromium/policies/managed/block-external-protocols.json /etc/opt/chrome/policies/managed/ && \
    cp /etc/chromium/policies/managed/block-external-protocols.json /etc/opt/chrome_for_testing/policies/managed/
COPY docker/start-environment.sh /usr/local/bin/start-environment
RUN chmod +x /usr/local/bin/start-environment
WORKDIR /workspace
EXPOSE 6010 6081
ENTRYPOINT ["/usr/bin/tini", "--", "/usr/local/bin/start-environment"]
