FROM eclipse-mosquitto:2.0
RUN install -d -m 0755 /etc/hmdm-mqtt
COPY --chown=1883:1883 --chmod=0400 acl /etc/hmdm-mqtt/acl
COPY --chmod=0444 mosquitto.conf /etc/hmdm-mqtt/mosquitto.conf
USER 1883:1883
CMD ["mosquitto", "-c", "/etc/hmdm-mqtt/mosquitto.conf"]
