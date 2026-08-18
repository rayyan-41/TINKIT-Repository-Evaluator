class AuthService:
    async def authenticate(self, username: str, password: str):
        return {"token": "test"}

    async def validate_token(self, token: str):
        return True
