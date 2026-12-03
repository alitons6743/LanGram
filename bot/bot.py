import os
import httpx
from aiogram import Bot, Dispatcher
from aiogram.filters import CommandStart
from aiogram.types import Message, InlineKeyboardMarkup, InlineKeyboardButton, CallbackQuery

TOKEN = os.environ["BOT_TOKEN"]
INTERNAL_KEY = os.environ["BOT_INTERNAL_KEY"]
API = os.getenv("API_BASE_URL", "http://localhost:8080")
bot = Bot(TOKEN)
dp = Dispatcher()

@dp.message(CommandStart())
async def start(message: Message):
    keyboard = InlineKeyboardMarkup(inline_keyboard=[
        [InlineKeyboardButton(text="Получить LanGram ID", callback_data="get_id")]
    ])
    await message.answer(
        "Добро пожаловать в LanGram!\n\n"
        "Здесь можно получить внутренний идентификатор для регистрации. "
        "Это НЕ телефонный номер: он не принимает SMS и звонки.",
        reply_markup=keyboard
    )

@dp.callback_query(lambda c: c.data == "get_id")
async def get_id(callback: CallbackQuery):
    if callback.message is None:
        await callback.answer()
        return
    async with httpx.AsyncClient(timeout=10) as client:
        try:
            response = await client.post(
                f"{API}/internal/registration/id",
                json={"telegram_chat_id": callback.message.chat.id},
                headers={"X-Internal-Key": INTERNAL_KEY}
            )
            response.raise_for_status()
            data = response.json()
        except Exception:
            await callback.message.answer("Не удалось создать ID. Попробуй немного позже.")
            await callback.answer()
            return
    await callback.message.answer(
        f"Твой LanGram ID:\n`{data['virtual_id']}`\n\n"
        "Скопируй его и введи в приложении LanGram. "
        "Когда приложение запросит подтверждение, код придёт сюда.",
        parse_mode="Markdown"
    )
    await callback.answer("ID создан")

async def main():
    await dp.start_polling(bot)

if __name__ == "__main__":
    import asyncio
    asyncio.run(main())
