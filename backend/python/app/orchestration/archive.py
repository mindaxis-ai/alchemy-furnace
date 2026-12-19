"""藏经阁只读 MCP 结果。引用元数据只从本轮已确认的工具结果取。"""

import json
import re
from dataclasses import dataclass, field
from typing import Literal

from pydantic import BaseModel, Field, ValidationError


class Evidence(BaseModel):
    evidence_id: str = Field(pattern=r"^ev_[0-9]+_[0-9a-f]{20}$")
    kb_name: str = ""
    title: str
    version: int
    paragraph: int
    line: int
    page: int | None = None
    quote: str

    def source(self) -> str:
        # 来源显示为纯文本，避免标题产生 Markdown 链接。
        label = " / ".join(filter(None, (self.kb_name, self.title)))
        label = re.sub(r"([\\`*_[\]<>|])", r"\\\1", " ".join(label.split())[:160])
        page = f"第{self.page}页 " if self.page else ""
        return (
            f"{label} v{self.version} {page}第{self.paragraph}段 第{self.line}行 "
            f"`{self.evidence_id}`"
        )


class Bundle(BaseModel):
    status: Literal["empty", "ok"]
    evidence: list[Evidence]


@dataclass
class ArchiveContext:
    sources: dict[str, Evidence] = field(default_factory=dict)
    other: list = field(default_factory=list)

    def prompt(self) -> str:
        data = {
            "archive": {key: item.model_dump() for key, item in self.sources.items()},
            "other_tools": self.other,
        }
        return json.dumps(data, ensure_ascii=False)

    def valid_refs(self, text: str) -> bool:
        return all(key in self.sources for key in re.findall(r"\[(A[0-9]+)\]", text))

    def cite(self, text: str) -> str:
        refs = dict.fromkeys(re.findall(r"\[(A[0-9]+)\]", text))
        if not self.valid_refs(text):
            raise ValueError("unknown archive reference")
        if not self.sources:
            return text
        # 没有行内引用时仅列检索来源，不声称具体论断得到验证。
        heading = "引用" if refs else "检索来源"
        keys = refs or list(self.sources)[:3]
        lines = [f"[{key}] {self.sources[key].source()}" for key in keys]
        return text + "\n\n" + heading + "\n\n" + "  \n".join(lines)


def archive_context(raw: str) -> ArchiveContext | None:
    if not raw:
        return None
    try:
        rows = json.loads(raw)
    except (ValueError, RecursionError):
        return None
    context = ArchiveContext()
    seen = set()
    found = False
    for row in rows if isinstance(rows, list) else [rows]:
        if isinstance(row, dict) and row.get("tool") in ("archive_search", "archive_read"):
            try:
                bundle = Bundle.model_validate_json(row.get("output"), strict=True)
            except ValidationError:
                context.other.append(row)
                continue
            found = True
            for item in bundle.evidence:
                if item.evidence_id not in seen:
                    context.sources[f"A{len(seen) + 1}"] = item
                    seen.add(item.evidence_id)
        else:
            context.other.append(row)
    return context if found else None
