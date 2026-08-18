from fastapi import APIRouter

router = APIRouter()

@router.post("/login")
async def login():
    return {"token": "test"}

@router.get("/me")
async def me():
    return {"user": "test"}
