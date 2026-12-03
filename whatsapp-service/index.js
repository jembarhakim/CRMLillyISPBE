const { Client, LocalAuth } = require('whatsapp-web.js');
const express = require('express');
const cors = require('cors');
const path = require('path');

const app = express();
const PORT = process.env.WHATSAPP_SERVICE_PORT || 3002;

class PlatformLocalAuth extends LocalAuth {
    async logout() {
        if (process.platform === 'win32') {
            // Chromium still holds profile database files while whatsapp-web.js handles logout.
            console.warn('[WA] Keeping the active Chromium profile after logout to avoid deleting locked files.');
            return;
        }
        await super.logout();
    }
}

// Middleware
app.use(cors());
app.use(express.json());

// Initialize WhatsApp client with proper session handling
const client = new Client({
    authStrategy: new PlatformLocalAuth({
        dataPath: path.join(__dirname, 'whatsapp-session'),
        clientId: 'whatsapp-client',
        rmMaxRetries: 20
    }),
    puppeteer: {
        headless: true,
        args: [
            '--no-sandbox',
            '--disable-setuid-sandbox',
            '--disable-dev-shm-usage',
            '--disable-accelerated-2d-canvas',
            '--no-first-run',
            '--no-zygote',
            '--disable-gpu'
        ]
    }
});

let isReady = false;
let clientReady = false;
let isAuthenticated = false;
let qrCode = null;

// Loading previous session
client.on('loading_screen', (percent, message) => {
    console.log(`[WA] Loading: ${percent}% - ${message}`);
});

// QR Code generation (QR hanya disimpan, ditampilkan di dashboard, tidak dicetak ke terminal)
client.on('qr', (qr) => {
    console.log('[WA] QR siap. Buka halaman WhatsApp Notifications di dashboard untuk scan.');
    qrCode = qr;
    isReady = false;
    clientReady = false;
});

// QR dibuang begitu sudah di-scan, supaya dashboard tidak menampilkan QR basi
client.on('authenticated', () => {
    if (isAuthenticated) return;
    isAuthenticated = true;
    console.log('[WA] Authenticated.');
    qrCode = null;
});

// Authentication successful
client.on('ready', () => {
    if (clientReady) return;
    console.log('\n✅ [WA] Client is ready! WhatsApp connected successfully!');
    console.log('[WA] You can now send messages.\n');
    isReady = true;
    clientReady = true;
    qrCode = null;
});

// Authentication failed
client.on('auth_failure', (msg) => {
    console.error('❌ [WA] Authentication failure:', msg);
    console.log('[WA] Check the dashboard for a new QR code to relink the account.');
    isReady = false;
    clientReady = false;
    isAuthenticated = false;
    qrCode = null;
});

// Disconnected
client.on('disconnected', (reason) => {
    console.log('⚠️ [WA] Client disconnected:', reason);
    isReady = false;
    clientReady = false;
    qrCode = null;
    if (reason === 'LOGOUT') {
        console.warn('[WA] WhatsApp logged out. A new QR code will be available in the dashboard to relink the account.');
        return;
    }
    console.error('[WA] Unexpected disconnection. Exiting so the service manager can restart the client.');
    setTimeout(() => process.exit(1), 1000);
});

client.on('message_ack', async (message, ack) => {
    const webhookUrl = process.env.WHATSAPP_STATUS_WEBHOOK_URL;
    const webhookToken = process.env.WHATSAPP_STATUS_WEBHOOK_TOKEN;
    if (!webhookUrl || !webhookToken || !message?.id?._serialized) return;

    const status = ack >= 2 ? 'delivered' : ack === 1 ? 'sent' : '';
    if (!status) return;

    for (const delay of [0, 1000, 3000]) {
        if (delay) await new Promise(resolve => setTimeout(resolve, delay));
        try {
            const response = await fetch(webhookUrl, {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                    'X-WhatsApp-Webhook-Token': webhookToken
                },
                body: JSON.stringify({
                    message_id: message.id._serialized,
                    status,
                    details: `whatsapp-web.js acknowledgement ${ack}`
                })
            });
            if (response.ok) return;
            console.error(`[WA] Delivery status callback failed: HTTP ${response.status}`);
        } catch (error) {
            console.error('[WA] Delivery status callback failed:', error.message);
        }
    }
});

// Initialize client
console.log('[WA] Initializing WhatsApp client...');
console.log('[WA] Checking for existing session...');
client.initialize().catch((error) => {
    isReady = false;
    clientReady = false;
    console.error('[WA] WhatsApp client initialization failed:', error);
    console.error('[WA] Exiting so the service manager can retry initialization.');
    setTimeout(() => process.exit(1), 1000);
});

// Helper function to normalize phone number
function normalizePhoneNumber(phone) {
    // Remove all whitespace and non-digit characters except +
    phone = phone.trim().replace(/[\s\-]/g, '');

    // Remove + if present
    if (phone.startsWith('+')) {
        phone = phone.substring(1);
    }

    // If starts with 0, replace with 62 (Indonesia country code)
    if (phone.startsWith('0')) {
        phone = '62' + phone.substring(1);
    }

    // If doesn't start with 62, add it (assuming Indonesian numbers)
    if (!phone.startsWith('62') && phone.length >= 9) {
        phone = '62' + phone;
    }

    return phone;
}

// Health check endpoint
app.get('/health', (req, res) => {
    res.json({
        status: 'ok',
        ready: isReady,
        clientReady: clientReady
    });
});

// Send message endpoint
app.post('/send-message', async (req, res) => {
    try {
        const { to, message } = req.body;

        // Validate input
        if (!to || !message) {
            return res.status(400).json({
                status: 'error',
                message: 'to and message are required'
            });
        }

        // Check if client is ready
        if (!isReady || !clientReady) {
            return res.status(503).json({
                status: 'error',
                message: 'WhatsApp client is not ready. Please scan QR code first.'
            });
        }

        // Normalize phone number
        const normalizedPhone = normalizePhoneNumber(to);
        const chatId = normalizedPhone + '@c.us';

        console.log(`[WA] Sending message to ${to} (normalized: ${normalizedPhone})`);

        // Send message
        const result = await client.sendMessage(chatId, message);
        const messageId = result?.id?._serialized || null;

        if (messageId) {
            console.log(`[WA] Message sent successfully to ${normalizedPhone}. Message ID: ${messageId}`);
        } else {
            console.warn(`[WA] Message send completed for ${normalizedPhone}, but WhatsApp returned no message ID.`);
        }

        res.json({
            status: 'success',
            message: messageId ? 'Message sent successfully' : 'Message send completed without a message ID',
            data: {
                to: normalizedPhone,
                original_to: to,
                message: message,
                message_id: messageId,
                sent_at: new Date().toISOString()
            }
        });

    } catch (error) {
        console.error('[WA] Error sending message:', error);
        res.status(500).json({
            status: 'error',
            message: error.message || 'Failed to send message'
        });
    }
});

// Get client status
app.get('/status', (req, res) => {
    res.json({
        status: isReady ? 'ready' : 'not_ready',
        clientReady: clientReady,
        qr_needed: !isReady && !clientReady,
        message: isReady ? 'WhatsApp is ready to send messages' :
            qrCode ? 'Scan QR code di dashboard untuk menghubungkan WhatsApp' :
                'Initializing WhatsApp client...'
    });
});

// Get QR code (dipakai dashboard lewat backend)
app.get('/qr', (req, res) => {
    if (qrCode) {
        res.json({
            qr: qrCode,
            message: 'Scan this QR code with WhatsApp app (Settings → Linked Devices)'
        });
    } else if (isReady) {
        res.json({
            message: 'WhatsApp is already connected. No QR code needed.'
        });
    } else {
        res.json({
            message: 'QR code not available yet. Please wait...'
        });
    }
});

// Start server
const server = app.listen(PORT, () => {
    console.log(`[WA Service] WhatsApp service running on port ${PORT}`);
    console.log(`[WA Service] Health check: http://localhost:${PORT}/health`);
    console.log(`[WA Service] Send message: POST http://localhost:${PORT}/send-message`);
});

// Graceful shutdown
let isShuttingDown = false;
async function shutdown(signal) {
    if (isShuttingDown) return;
    isShuttingDown = true;
    console.log(`\n[WA Service] Shutting down after ${signal}...`);
    server.close();
    try {
        await client.destroy();
    } catch (error) {
        console.error('[WA Service] Failed to close the WhatsApp client cleanly:', error);
        process.exitCode = 1;
    }
}

process.once('SIGINT', () => void shutdown('SIGINT'));
process.once('SIGTERM', () => void shutdown('SIGTERM'));