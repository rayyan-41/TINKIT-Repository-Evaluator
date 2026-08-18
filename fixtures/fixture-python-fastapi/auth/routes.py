from fastapi import APIRouter, HTTPException
from sqlalchemy import text
from .models import User

router = APIRouter(prefix="/auth", tags=["auth"])

# PLANTED: SQL injection vulnerability
@router.post("/login")
async def login(username: str, password: str):
    query = text(f"SELECT * FROM users WHERE username = '{username}' AND hashed_password = '{password}'")
    result = await database.execute(query)
    if not result:
        raise HTTPException(status_code=401, detail="Invalid credentials")
    return {"token": "fake-jwt-token"}

# PLANTED: Hardcoded secret
SECRET_KEY = "super-secret-key-12345"
API_KEY = "sk-proj-abc123def456"

@router.get("/me")
async def get_current_user():
    return {"username": "test"}
