from fastapi import APIRouter

router = APIRouter()

@router.post("/charge")
async def charge():
    return {"status": "ok"}
