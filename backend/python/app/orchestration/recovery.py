"""单聊取消与草稿续写。只在本轮内部使用未校验的文本。"""

import asyncio
from contextlib import aclosing

from langchain_core.messages import AIMessage, HumanMessage


async def cancellable(work, token):
    """停止时取消正在等待的请求，并等待流关闭再交回检查点。"""
    if token is None:
        return await work
    task = asyncio.create_task(work)
    stop = asyncio.create_task(token.wait())
    try:
        await asyncio.wait((task, stop), return_when=asyncio.FIRST_COMPLETED)
        if task.done():
            return task.result()
        return None
    finally:
        for pending in (task, stop):
            pending.cancel()
        await asyncio.gather(task, stop, return_exceptions=True)


def stitch(prefix: str, suffix: str) -> str:
    # 仅去除确切重复的长边界，避免误删短词和标点。
    for size in range(min(256, len(prefix), len(suffix)), 5, -1):
        if prefix.endswith(suffix[:size]):
            return prefix + suffix[size:]
    return prefix + suffix


async def read_draft(model, messages, budget, state, token):
    prefix = state.get("partial_draft", "")
    if prefix:
        messages = [
            *messages,
            AIMessage(content=prefix),
            HumanMessage(content="上一条回答中断。紧接断点补完剩余正文，勿重复已有内容或解释续写。"),
        ]
    limit = budget.max_tokens
    if budget.max_chars and prefix:
        remaining = max(0, budget.max_chars - len(prefix))
        limit = min(limit, max(32, remaining * 2))
    parts = []
    truncated = False

    async def consume():
        nonlocal truncated
        async with aclosing(model.astream(messages, max_tokens=limit)) as stream:
            async for chunk in stream:
                content = chunk.content if isinstance(chunk.content, str) else chunk.text()
                if content:
                    parts.append(content)
                if chunk.response_metadata.get("finish_reason") in ("length", "max_tokens"):
                    truncated = True
        return True

    try:
        complete = await cancellable(consume(), token)
    except Exception as exc:
        status = getattr(exc, "status_code", None)
        if status is not None and 400 <= status < 500 and status not in (408, 429):
            raise
        if not parts and not isinstance(exc, (TimeoutError, ConnectionError, OSError)) and (
            status not in (408, 429) and not (status and status >= 500)
            and type(exc).__name__ not in ("APIConnectionError", "APITimeoutError", "RemoteProtocolError", "ReadError")
        ):
            raise
        complete = False
    text = stitch(prefix, "".join(parts))
    if complete and not truncated and (not prefix or text != prefix):
        return text, None
    if state.get("generation_interruptions", 0) >= 2:
        raise ValueError("continuation limit reached")
    return text, (token.reason if token and token.is_cancelled else "interrupted")
