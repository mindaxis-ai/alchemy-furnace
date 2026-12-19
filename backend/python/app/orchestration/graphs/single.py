"""单聊的生成与编辑分别在根图提交，续跑时跳过已完成的生成。"""

from langgraph.graph import END, StateGraph
from langgraph.runtime import Runtime

from app.orchestration.contracts import ConversationState, RuntimeContext
from app.orchestration.graphs import daoist
from app.orchestration.recovery import cancellable


async def generate_single(state: ConversationState, runtime: Runtime[RuntimeContext]):
    token = runtime.context.cancellation
    if token and token.is_cancelled:
        return {"outcome": token.reason}
    if state.get("draft_reply"):
        return {}
    work = dict(state, inline_humanizer=not state["history_snapshot"])
    work.update(daoist.select_memories(work))
    work.update(daoist.compile_prompt(work, runtime))
    result = await daoist.invoke_model(work, runtime)
    return {**result, "inline_humanizer": work["inline_humanizer"]}


async def edit_single(state: ConversationState, runtime: Runtime[RuntimeContext]):
    token = runtime.context.cancellation
    if token and token.is_cancelled:
        return {"outcome": token.reason}
    # 重建提示用于泄露检查，避免在 SQLite 中再存一份整个提示。
    work = dict(state)
    work.update(daoist.select_memories(work))
    work.update(daoist.compile_prompt(work, runtime, announce=False))
    for _ in range(2):
        result = await cancellable(daoist.humanize_reply(work, runtime), token)
        if result is None or (token and token.is_cancelled):
            return {"outcome": token.reason, "humanizer_retries": work.get("humanizer_retries", 0)}
        work.update(result)
        decision = daoist.validate_final_reply(work, runtime)
        if not decision["retry_pending"]:
            return {"replies": decision["replies"], "outcome": "completed"}
        work.update(decision)
    raise ValueError("editor retry limit reached")


def add_single_nodes(graph: StateGraph):
    graph.add_node("generate_single", generate_single)
    graph.add_node("edit_single", edit_single)
    graph.add_conditional_edges(
        "generate_single",
        lambda state: END if state.get("outcome") else "edit_single",
        [END, "edit_single"],
    )
    graph.add_edge("edit_single", END)


def build_single_graph() -> StateGraph:
    graph = StateGraph(state_schema=ConversationState, context_schema=RuntimeContext)
    add_single_nodes(graph)
    graph.set_entry_point("generate_single")
    return graph
