const express = require('express');
const router = express.Router();

router.post('/', async (req, res) => {
    const order = await prisma.order.create({ data: req.body });
    res.json(order);
});

router.get('/:id', async (req, res) => {
    const order = await prisma.order.findUnique({ where: { id: req.params.id } });
    res.json(order);
});

module.exports = router;
