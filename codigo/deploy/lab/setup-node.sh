#!/usr/bin/env bash
# setup-node.sh — provisiona un nodo del lab de ION Server (US-003).
# Idempotente. Deja el nodo ALWAYS-ON (incl. WiFi power-save off) y con el
# toolchain del datapath + Soft-RoCE. Requiere sudo (sin contraseña recomendado).
#
#   curl/scp este archivo al nodo y:  bash setup-node.sh
#
# Lección aprendida: enmascarar sleep.target NO basta si el nodo está en WiFi —
# el power-save del adaptador tira el enlace. Por eso se desactiva explícitamente.
set -uo pipefail
export DEBIAN_FRONTEND=noninteractive

echo "== 1) always-on: enmascarar suspensión/hibernación =="
sudo systemctl mask sleep.target suspend.target hibernate.target hybrid-sleep.target >/dev/null 2>&1
sudo install -d /etc/systemd/logind.conf.d
printf '[Login]\nIdleAction=ignore\nHandleSuspendKey=ignore\nHandleHibernateKey=ignore\nHandleLidSwitch=ignore\nHandleLidSwitchDocked=ignore\nHandleLidSwitchExternalPower=ignore\n' | sudo tee /etc/systemd/logind.conf.d/ion-alwayson.conf >/dev/null
sudo systemctl restart systemd-logind 2>/dev/null || true

echo "== 2) GNOME sin auto-suspensión ni apagado de pantalla (best-effort) =="
gu=$(loginctl --no-legend list-sessions 2>/dev/null | awk '/seat/{print $3; exit}')
if [ -n "${gu:-}" ]; then
  uid=$(id -u "$gu"); run="sudo -u $gu DBUS_SESSION_BUS_ADDRESS=unix:path=/run/user/$uid/bus"
  $run gsettings set org.gnome.settings-daemon.plugins.power sleep-inactive-ac-type 'nothing' 2>/dev/null || true
  $run gsettings set org.gnome.settings-daemon.plugins.power sleep-inactive-battery-type 'nothing' 2>/dev/null || true
  $run gsettings set org.gnome.desktop.session idle-delay 0 2>/dev/null || true
fi

echo "== 3) WiFi power-save OFF (clave para que el nodo no caiga de la red) =="
dev=$(ip -o -4 route show default | awk '{print $5; exit}')
if [ -n "${dev:-}" ]; then
  sudo iw dev "$dev" set power_save off 2>/dev/null || true
  conn=$(nmcli -t -f NAME,DEVICE c show --active 2>/dev/null | awk -F: -v d="$dev" '$2==d{print $1; exit}')
  [ -n "${conn:-}" ] && sudo nmcli connection modify "$conn" wifi.powersave 2 2>/dev/null || true
  sudo tee /etc/systemd/system/wifi-nopowersave.service >/dev/null <<UNIT
[Unit]
After=network-online.target
Wants=network-online.target
[Service]
Type=oneshot
ExecStart=/usr/sbin/iw dev $dev set power_save off
RemainAfterExit=yes
[Install]
WantedBy=multi-user.target
UNIT
  sudo systemctl enable wifi-nopowersave.service >/dev/null 2>&1 || true
fi

echo "== 4) toolchain del datapath =="
sudo apt-get update -y >/dev/null 2>&1
sudo apt-get install -y build-essential git protobuf-compiler rdma-core ibverbs-utils librdmacm-dev libibverbs-dev perftest "linux-headers-$(uname -r)" >/dev/null 2>&1 || \
  sudo apt-get install -y build-essential git rdma-core ibverbs-utils linux-headers-generic >/dev/null 2>&1
if [ ! -x /usr/local/go/bin/go ]; then
  wget -qO /tmp/go.tgz https://dl.google.com/go/go1.24.4.linux-amd64.tar.gz && sudo rm -rf /usr/local/go && sudo tar -C /usr/local -xzf /tmp/go.tgz
fi
echo 'export PATH=$PATH:/usr/local/go/bin' | sudo tee /etc/profile.d/go.sh >/dev/null

echo "== 5) Soft-RoCE (rxe) persistente =="
sudo modprobe rdma_rxe 2>/dev/null || true
echo rdma_rxe | sudo tee /etc/modules-load.d/rdma-rxe.conf >/dev/null
sudo rdma link add rxe0 type rxe netdev "$dev" 2>/dev/null || true
sudo tee /etc/systemd/system/soft-roce.service >/dev/null <<UNIT
[Unit]
After=network-online.target
Wants=network-online.target
[Service]
Type=oneshot
ExecStart=/bin/bash -c 'modprobe rdma_rxe; rdma link add rxe0 type rxe netdev $dev 2>/dev/null || true'
RemainAfterExit=yes
[Install]
WantedBy=multi-user.target
UNIT
sudo systemctl enable soft-roce.service >/dev/null 2>&1 || true

echo "== verificación =="
echo -n "sleep: "; systemctl is-enabled sleep.target 2>&1
echo -n "wifi power_save: "; iw dev "$dev" get power_save 2>/dev/null || echo n/d
echo -n "go: "; /usr/local/go/bin/go version 2>/dev/null || echo "NO go"
echo -n "rxe0: "; rdma link show 2>/dev/null | head -1 || echo "NO rxe"
echo "setup-node.sh COMPLETADO"
