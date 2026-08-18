const express = require('express');
const authRoutes = require('./auth/routes');
const orderRoutes = require('./orders/routes');

const app = express();
app.use(express.json());
app.use('/auth', authRoutes);
app.use('/orders', orderRoutes);

app.get('/health', (req, res) => {
    res.json({ status: 'ok' });
});

app.listen(3000);
