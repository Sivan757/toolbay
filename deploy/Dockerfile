FROM mirror.ccs.tencentyun.com/library/alpine:3.21

RUN sed -i 's/dl-cdn.alpinelinux.org/mirrors.cloud.tencent.com/g' /etc/apk/repositories \
    && apk add --no-cache ca-certificates tzdata \
    && mkdir -p /pb_data

COPY toolbay-linux-amd64 /usr/local/bin/toolbay
RUN chmod +x /usr/local/bin/toolbay

ENV TZ=Asia/Shanghai \
    TOOLBAY_PORT=6080 \
    TOOLBAY_SANDBOX_PORT=6081 \
    TOOLBAY_DATA_DIR=/pb_data

EXPOSE 6080 6081

VOLUME ["/pb_data"]

HEALTHCHECK --interval=15s --timeout=5s --start-period=10s --retries=3 \
    CMD wget -qO- http://127.0.0.1:6080/api/toolbay/health >/dev/null || exit 1

ENTRYPOINT ["/usr/local/bin/toolbay"]
