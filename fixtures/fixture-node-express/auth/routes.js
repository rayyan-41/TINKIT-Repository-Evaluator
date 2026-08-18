const express = require('express');
const router = express.Router();

// PLANTED: SQL injection via string concatenation
router.post('/login', async (req, res) => {
    const { username, password } = req.body;
    const query = `SELECT * FROM users WHERE username = '${username}' AND password = '${password}'`;
    const user = await db.query(query);
    if (!user) return res.status(401).json({ error: 'Invalid' });
    res.json({ token: 'jwt-token' });
});

// PLANTED: Hardcoded secret
const JWT_SECRET = 'my-super-secret-jwt-key-12345';

router.get('/me', (req, res) => {
    res.json({ username: 'test' });
});

module.exports = router;
