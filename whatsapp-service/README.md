# WhatsApp Service using whatsapp-web.js

This service uses [whatsapp-web.js](https://wwebjs.dev/) to send WhatsApp messages using your own WhatsApp number.

## Setup

1. **Install dependencies:**
   ```bash
   cd whatsapp-service
   npm install
   ```

2. **On Windows, install and start the background service:**
   ```powershell
   npm run service:install
   ```
   This registers and starts a Windows Scheduled Task for the current Windows user. It starts the service at sign-in and retries if the Node process crashes. Service output is written to `whatsapp-service-output.log`; task lifecycle messages go to `whatsapp-service-task.log`.

   To remove automatic startup:
   ```powershell
   npm run service:uninstall
   ```

   The task starts when this Windows user signs in; it does not run before sign-in.
   If port 3002 is already occupied by a manually started instance, the task waits for that process to exit rather than launching a duplicate.

3. **Scan QR Code:**
   - Open the WhatsApp Notifications page in the dashboard to view the QR code
   - Open WhatsApp on your phone
   - Go to Settings → Linked Devices
   - Tap "Link a Device"
   - Scan the QR code displayed in the dashboard
   - The service will automatically connect and be ready to send messages

   `npm start` remains available for foreground debugging. Do not run it at the same time as the scheduled task.

4. **Environment Variables (optional):**
   ```bash
   WHATSAPP_SERVICE_PORT=3002  # Default: 3002
   WHATSAPP_STATUS_WEBHOOK_URL=http://localhost:3001/api/webhook/wa/status
   WHATSAPP_STATUS_WEBHOOK_TOKEN=the_same_secret_as_the_backend
   ```

## API Endpoints

### Health Check
```
GET /health
```
Returns the service status and whether WhatsApp is ready.

### Send Message
```
POST /send-message
Content-Type: application/json

{
  "to": "08970833338",
  "message": "Your message here"
}
```

Response:
```json
{
  "status": "success",
  "message": "Message sent successfully",
  "data": {
    "to": "628970833338",
    "original_to": "08970833338",
    "message": "Your message here",
    "message_id": "...",
    "sent_at": "2025-01-04T10:30:00.000Z"
  }
}
```

### Get Status
```
GET /status
```
Returns whether the WhatsApp client is ready to send messages.

## Running as a Service

### Using PM2
```bash
pm2 start index.js --name whatsapp-service
pm2 save
```

### Using systemd (Linux)
Create `/etc/systemd/system/whatsapp-service.service`:
```ini
[Unit]
Description=WhatsApp Service
After=network.target

[Service]
Type=simple
User=your-user
WorkingDirectory=/path/to/whatsapp-service
ExecStart=/usr/bin/node index.js
Restart=always

[Install]
WantedBy=multi-user.target
```

Then:
```bash
sudo systemctl enable whatsapp-service
sudo systemctl start whatsapp-service
```

## Notes

- The service stores authentication data in `whatsapp-session` beside `index.js`
- After the first scan, you normally do not need to scan again. If WhatsApp logs out the linked device, scan the new QR code from the dashboard; a QR scan cannot be bypassed.
- Phone numbers are automatically normalized (08xxx → 628xxx)
- The service runs on port 3002 by default
- When both status callback variables are set, sent/delivered acknowledgements are posted to the backend notification queue.

## Troubleshooting

1. **QR Code not showing**: Make sure you have `qrcode-terminal` installed
2. **Connection lost**: Check the dashboard and `whatsapp-service.log`. The Windows task restarts the Node process after unexpected exits. If WhatsApp has logged out the linked device, scan the new QR code.
3. **Message not sending**: Check if WhatsApp client is ready via `/health` endpoint





