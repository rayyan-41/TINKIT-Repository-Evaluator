from fastapi import APIRouter

router = APIRouter(prefix="/payments", tags=["payments"])

@router.post("/charge")
async def create_charge(amount: float, currency: str = "usd"):
    return {"status": "success", "amount": amount}

@router.get("/history")
async def get_payment_history():
    return {"payments": []}
