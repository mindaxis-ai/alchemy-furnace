"""根图保存语义、预算、单聊生成与编辑结果。群聊按发言人差集恢复。"""

from __future__ import annotations

from typing import Any

from langgraph.graph import END, StateGraph
from langgraph.runtime import Runtime

from app.orchestration.contracts import (
    ConversationState,
    ResponseBudget,
    RuntimeContext,
    SemanticUnderstanding,
    UserTurnSnapshot,
)
from app.orchestration.director import build_response_budget
from app.orchestration.graphs.daoist import _TRANSIENT_CHANNELS, build_daoist_graph
from app.orchestration.graphs.group import build_group_graph
from app.orchestration.graphs.single import add_single_nodes
from app.orchestration.recovery import cancellable
from app.orchestration.semantics import analyze_semantics


def hydrate_context(state: ConversationState) -> dict[str, Any]:
    """补全空待发言列表：以全体道人作为未派发言人（残缺输入/续跑兜底）。"""
    if state.get("pending_agent_ids"):
        return {}
    return {"pending_agent_ids": [a["agent_id"] for a in state["agent_snapshots"]]}


async def understand_turn(
    state: ConversationState, runtime: Runtime[RuntimeContext]
) -> dict[str, Any]:
    """每个新用户轮只分析一次；续跑沿用检查点中的严格结构。"""
    existing = state.get("semantic_understanding")
    if existing is not None:
        try:
            SemanticUnderstanding.model_validate(existing)
            return {}
        except Exception:
            pass
    if state["session_type"] == "single":
        understood = await cancellable(
            analyze_semantics(state, runtime.context), runtime.context.cancellation
        )
        if understood is None:
            return {"outcome": runtime.context.cancellation.reason}
    else:
        understood = await analyze_semantics(state, runtime.context)
    return {"semantic_understanding": understood.model_dump()}


def direct_response(state: ConversationState) -> dict[str, Any]:
    """把校验后的语义结果换成确定性预算；续跑不重复计算。"""
    existing = state.get("response_budget")
    if existing is not None:
        try:
            ResponseBudget.model_validate(existing)
            return {}
        except Exception:
            pass
    understood = SemanticUnderstanding.model_validate(state["semantic_understanding"])
    user_text = UserTurnSnapshot.model_validate(state["user_turn"]).text
    budget = build_response_budget(understood, user_text, state["session_type"])
    return {"response_budget": budget.model_dump()}


def build_conversation_graph() -> StateGraph:
    """ConversationGraph：单/群聊一次用户轮，state_schema=ConversationState。

    以共享 DaoistGraph 装配 single/group 子图并在此编译；调用方
    （ConversationRuntime）再对整图 .compile(checkpointer=...)。
    """
    compiled_group = build_group_graph(build_daoist_graph()).compile()

    async def dispatch_session(
        state: ConversationState, runtime: Runtime[RuntimeContext]
    ) -> dict[str, Any]:
        ctx = runtime.context
        # 剔除瞬时通道：子图运行期产物（draft/记忆选择等）不并回顶层。
        slice_state: ConversationState = {
            k: v for k, v in state.items() if k not in _TRANSIENT_CHANNELS
        }
        result = await compiled_group.ainvoke(slice_state, context=ctx)
        # 并回路由相关通道：顶层检查点携带计划与已完成回复（resume 差集依据），
        # 以及收束裁决（outcome/pending）——值以子图最终态为准。
        return {
            "replies": result.get("replies") or [],
            "memory_proposals": result.get("memory_proposals") or [],
            "pending_agent_ids": result.get("pending_agent_ids") or [],
            "directive": result.get("directive"),
            "speaking_plan": result.get("speaking_plan"),
            "semantic_understanding": result.get("semantic_understanding")
            or state.get("semantic_understanding"),
            "response_budget": result.get("response_budget")
            or state.get("response_budget"),
            "outcome": result.get("outcome"),
        }

    graph = StateGraph(state_schema=ConversationState, context_schema=RuntimeContext)
    graph.add_node("hydrate_context", hydrate_context)
    graph.add_node("understand_turn", understand_turn)
    graph.add_node("direct_response", direct_response)
    graph.add_node("dispatch_session", dispatch_session)
    graph.add_edge("hydrate_context", "understand_turn")
    graph.add_conditional_edges(
        "understand_turn", lambda s: END if s.get("outcome") else "direct_response",
        [END, "direct_response"],
    )
    add_single_nodes(graph)
    graph.add_conditional_edges("direct_response", lambda s: s["session_type"],
                                {"single": "generate_single", "group": "dispatch_session"})
    graph.add_edge("dispatch_session", END)
    graph.set_entry_point("hydrate_context")
    graph.set_finish_point("dispatch_session")
    return graph
