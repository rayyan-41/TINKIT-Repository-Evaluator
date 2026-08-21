from fastapi import FastAPI
from auth.routes import router as auth_router
from payments.routes import router as payments_router

app = FastAPI(title="Test API")
app.include_router(auth_router)
app.include_router(payments_router)

@app.get("/health")
async def health():
    return {"status": "ok"}
