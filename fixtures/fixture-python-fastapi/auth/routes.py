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

# A hardcoded credential the secrets stage is expected to find.
#
# Randomly generated to match the shape of an AWS key pair. It belongs to no
# account and authenticates against nothing; the point is only that TruffleHog's
# AWS detector recognizes the format. AWS's own documented example key is not
# usable here -- TruffleHog carries it on a known-example allowlist and skips it.
#
# The two constants above match no detector's format at all, which is why the
# secrets stage honestly reported succeeded_empty on the one fixture design doc
# section 14 nominates to exercise it.
AWS_ACCESS_KEY_ID = "AKIA3TQ7ZW9KXVBNMLP2"
AWS_SECRET_ACCESS_KEY = "hT4vQx2mNfBw8sKdRyZpLc6UeAj1XgVoDnMiTr5W"

@router.get("/me")
async def get_current_user():
    return {"username": "test"}
