# Бесплатный деплой 24/7 — Oracle Cloud Always Free

Это самое стабильное **полностью бесплатное** решение «навсегда» (не trial на месяц):
бесплатная VM в [Oracle Cloud Free Tier](https://www.oracle.com/cloud/free/).

Другие «free» PaaS часто засыпают, режут кредиты или требуют карту с автосписанием.
Oracle Always Free = своя маленькая Linux-машина, бот крутится даже когда твой ПК выключен.

## 1. Создай бесплатный аккаунт Oracle

1. Зайди на https://www.oracle.com/cloud/free/ и зарегистрируйся  
2. В консоли: **Compute → Instances → Create instance**  
3. Выбери:
   - Image: **Ubuntu 22.04**
   - Shape: **VM.Standard.A1.Flex** (Ampere ARM) — 1 OCPU / 6 GB RAM достаточно  
     (если A1 недоступен в регионе — возьми **VM.Standard.E2.1.Micro** AMD)
4. Добавь свой SSH-ключ, создай инстанс
5. В **Networking** открой исходящий интернет (по умолчанию обычно уже есть).  
   Входящие порты боту **не нужны** (он сам ходит в Telegram/сайты).

## 2. Подключись по SSH

```bash
ssh -i путь/к/ключу ubuntu@ПУБЛИЧНЫЙ_IP
```

## 3. Установи Go или просто залей бинарник

### Вариант A — бинарник с твоего ПК (проще)

На своём компьютере (из папки проекта):

```bash
# Linux ARM (Oracle A1):
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o hata-tracker ./cmd/bot

# Linux AMD (E2.1.Micro):
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o hata-tracker ./cmd/bot
```

Залей на сервер:

```bash
scp -i путь/к/ключу hata-tracker ubuntu@IP:/tmp/
scp -i путь/к/ключу .env ubuntu@IP:/tmp/
scp -i путь/к/ключу deploy/hata-tracker.service ubuntu@IP:/tmp/
```

На сервере:

```bash
sudo useradd -r -s /usr/sbin/nologin hata || true
sudo mkdir -p /opt/hata-tracker
sudo mv /tmp/hata-tracker /opt/hata-tracker/
sudo mv /tmp/.env /opt/hata-tracker/
sudo chmod +x /opt/hata-tracker/hata-tracker
sudo chown -R hata:hata /opt/hata-tracker
sudo mv /tmp/hata-tracker.service /etc/systemd/system/
sudo systemctl daemon-reload
sudo systemctl enable --now hata-tracker
sudo systemctl status hata-tracker
```

В `.env` на сервере укажи:

```env
BOT_TOKEN=твой_токен
DATABASE_PATH=/opt/hata-tracker/hata.db
POLL_INTERVAL_SEC=75
MAX_LISTING_AGE_MIN=5
MAX_ALERTS_PER_TICK=5
```

### Вариант B — Docker

```bash
sudo apt update && sudo apt install -y docker.io
sudo usermod -aG docker ubuntu
# перелогинься в SSH
git clone <твой-репо> hata-tracker && cd hata-tracker
# или скопируй проект scp/rsync
sudo docker build -t hata-tracker .
sudo docker run -d --name hata --restart=always \
  --env-file .env \
  -v hata-data:/data \
  hata-tracker
```

## 4. Проверка

```bash
sudo journalctl -u hata-tracker -f
# должно быть: authorized as @hata_tracker_bot / live mode since ...
```

В Telegram: `/start` → кнопки меню → `✅ Алерты вкл`.

## Важно

- Токен только в `.env` на сервере, не в git  
- Always Free лимиты: следи, чтобы инстанс был именно **Always Free-eligible** shape  
- Если Oracle не даёт аккаунт — запасной бесплатный путь почти нереален для 24/7 без sleep; тогда только мини-VPS за ~3–5€/мес (Hetzner/Timeweb и т.п.)

## Обновление бота

```bash
# локально
GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -o hata-tracker ./cmd/bot
scp -i ключ hata-tracker ubuntu@IP:/tmp/
# на сервере
sudo systemctl stop hata-tracker
sudo mv /tmp/hata-tracker /opt/hata-tracker/
sudo chmod +x /opt/hata-tracker/hata-tracker
sudo chown hata:hata /opt/hata-tracker/hata-tracker
sudo systemctl start hata-tracker
```
