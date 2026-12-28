"""Deterministic temporal mention harvester & directional anchor feature extractor
for AsterCore `step-time-kb-v1.0.0`.

Every normalization, regex rule, FNV-1a hash, and dense feature slot here is
mirrored 1-to-1 in pure Go (`AsterCore/asterdoc/steptime_kb.go`) and verified
for bit-exact parity via `golden_parity.json`.
"""
from __future__ import annotations

import math
import re
from dataclasses import dataclass
from typing import Dict, List, Tuple

HASH_BUCKETS = 2048
DENSE_DIM = 32
HIDDEN_DIM = 32

ROLE_LABELS = ["hands_on", "wait", "cycle", "ignore"]
ANCHOR_LABELS = ["step_duration", "overnight_wait", "followup_offset", "noise"]

LINE_KIND_TITLE = 0
LINE_KIND_TASK = 1
LINE_KIND_LIST = 2
LINE_KIND_QUOTE = 3
LINE_KIND_PROSE = 4


@dataclass
class TemporalMention:
    start: int          # rune index in original line
    end: int            # rune index in original line (exclusive)
    raw: str
    duration_sec: int   # 0 for overnight/ambiguous
    is_overnight: bool
    is_cycle: bool
    cycle_count: int
    cycle_unit_sec: int
    is_range: bool
    unit_kind: str      # "sec" | "min" | "hour" | "overnight" | "day_plus"


# Full-width normalization map (exact match in Go)
_FULLWIDTH_MAP = str.maketrans({
    "（": "(", "）": ")", "：": ":", "，": ",", "；": ";", "。": ".",
    "～": "~", "—": "-", "–": "-", "－": "-", "×": "x", "＊": "*",
    "℃": "°c", "μ": "u", "µ": "u", "\u3000": " ", "\t": " ",
})


def normalize_for_features(text: str) -> str:
    return text.translate(_FULLWIDTH_MAP).lower()


# ---------------------------------------------------------------------------
# Stage 1: Deterministic Temporal Mention Harvester
# ---------------------------------------------------------------------------

# 1) Cycle patterns:
#    - "3×5 min", "3 x 5min", "3*10分钟"
#    - "洗3次，每次5min", "洗涤 3 次, 每次 5 分钟", "重复3轮每轮10min", "3 cycles of 5 min"
_RE_CYCLE_MUL = re.compile(
    r"(?<![a-zA-Z0-9.])(\d{1,2})\s*[×xX\*]\s*(\d+(?:\.\d+)?)\s*"
    r"(hours?|hrs?|hr|h|mins?|minutes?|min|m|secs?|seconds?|sec|s|小时|分钟|分|秒)"
    r"(?![a-zA-Z0-9/²³])",
    re.IGNORECASE,
)
_RE_CYCLE_ZH = re.compile(
    r"(\d{1,2})\s*[次轮遍回]\s*[,，、\s]*每[次轮遍回]\s*(\d+(?:\.\d+)?)\s*"
    r"(hours?|hrs?|hr|h|mins?|minutes?|min|m|secs?|seconds?|sec|s|小时|分钟|分|秒)"
    r"(?![a-zA-Z0-9/²³])",
    re.IGNORECASE,
)
_RE_CYCLE_EN = re.compile(
    r"(?<![a-zA-Z0-9.])(\d{1,2})\s*(?:cycles?|rounds?|times?)\s*(?:of\s*)?(\d+(?:\.\d+)?)\s*"
    r"(hours?|hrs?|hr|h|mins?|minutes?|min|m|secs?|seconds?|sec|s)"
    r"(?![a-zA-Z0-9/²³])",
    re.IGNORECASE,
)

# 2) Compound hour+minute: "1h30m", "1h 30min", "2小时30分钟", "1小时20分"
_RE_COMPOUND_HM = re.compile(
    r"(?<![a-zA-Z0-9.])(\d+(?:\.\d+)?)\s*(?:hours?|hrs?|hr|h|小时)\s*"
    r"(\d+(?:\.\d+)?)\s*(?:mins?|minutes?|min|m|分钟|分)(?![a-zA-Z0-9/²³])",
    re.IGNORECASE,
)

# 3) Range duration: "15-20 min", "1~2 h", "30–60 s", "15 to 20 min", "3-5 天"
_RE_RANGE_DUR = re.compile(
    r"(?<![a-zA-Z0-9.])(\d+(?:\.\d+)?)\s*(?:[-~–—～]|to|至|到)\s*(\d+(?:\.\d+)?)\s*"
    r"(years?|yrs?|months?|mos?|weeks?|wks?|wk|days?|hours?|hrs?|hr|mins?|minutes?|min|secs?|seconds?|sec|"
    r"个月|月|年|周|天|小时|分钟|分|秒|(?<=\d)[dhms])(?![a-zA-Z0-9/²³])",
    re.IGNORECASE,
)

# 4) Single explicit duration:
#    NOTE: bare single-letter `m`, `s`, `h`, `d` must NOT collide with mL/mg/mm/mM/mol/ms/Hz/W/D3!
#    - Explicit multi-char or Chinese units allow optional whitespace: "30 min", "2 小时", "7 天", "6 个月"
#    - Single-letter h/m/s/d:
#      - h/H: allow optional space ("2 h", "2h") as long as not followed by letter/slash (blocks Hz, hPa)
#      - m: ONLY lowercase `m` attached to digit ("30m") OR followed by nothing else (blocks "5 m" meters, "5 M" molar, "5 mg", "5 mL")
#      - s: ONLY lowercase `s` ("30s", "30 s") not followed by letter/slash (blocks "50 S" Svedberg)
#      - d: ONLY lowercase `d` ("7d", "7 d") not preceded by "d"/"day" and not followed by letter/slash
_RE_SINGLE_DUR = re.compile(
    r"(?<![a-zA-Z0-9._])(\d+(?:\.\d+)?)"
    r"(?:"
    r"\s*(years?|yrs?|months?|mos?|weeks?|wks?|wk|days?|hours?|hrs?|hr|mins?|minutes?|min|secs?|seconds?|sec|个月|个月内|年|周|天|小时|分钟|分|秒)"
    r"|\s*(h|H|s|d)"
    r"|(m)"
    r")"
    r"(?![a-zA-Z0-9/²³])"
)

# 5) Chinese colloquial durations: "半小时", "半个小时", "一刻钟", "半分钟", "半天"
_RE_COLLOQUIAL = re.compile(r"(半个小时|半小时|一刻钟|半分钟|半天)")

# 6) Overnight keywords: "过夜", "整夜", "通宵", "overnight", "O/N"
_RE_OVERNIGHT = re.compile(
    r"(过夜|整夜|通宵|(?<![a-zA-Z])overnight(?![a-zA-Z])|(?<![a-zA-Z])o/n(?![a-zA-Z]))",
    re.IGNORECASE,
)


def _unit_to_sec_and_kind(unit: str) -> Tuple[float, str]:
    u = unit.strip().lower()
    if u in ("s", "sec", "secs", "second", "seconds", "秒"):
        return 1.0, "sec"
    if u in ("m", "min", "mins", "minute", "minutes", "分", "分钟"):
        return 60.0, "min"
    if u in ("h", "hr", "hrs", "hour", "hours", "小时"):
        return 3600.0, "hour"
    if u in ("d", "day", "days", "天"):
        return 86400.0, "day_plus"
    if u in ("wk", "wks", "week", "weeks", "周"):
        return 7 * 86400.0, "day_plus"
    if u in ("mo", "mos", "month", "months", "个月", "个月内", "月"):
        return 30 * 86400.0, "day_plus"
    if u in ("yr", "yrs", "year", "years", "年"):
        return 365 * 86400.0, "day_plus"
    return 0.0, ""


def _overlaps(span: Tuple[int, int], used: List[Tuple[int, int]]) -> bool:
    s, e = span
    for us, ue in used:
        if s < ue and e > us:
            return True
    return False


def _is_false_unit_context(line: str, start: int, end: int, unit_raw: str) -> bool:
    """Guard against wet-lab non-time units like '5分之1', 'pH 7.4', '2D', '3D', '100 rpm', '50 s/cm'."""
    u = unit_raw.strip()
    after = line[end : end + 4].lower()
    before = line[max(0, start - 6) : start].lower()
    # "5分之1" / "3分之一" / "10分贝" / "评分 5 分" / "分子量"
    if u == "分":
        if after.startswith(("之", "子", "贝", "离", "装", "散", "段", "级", "层", "液", "析", "布")):
            return True
        if any(k in before for k in ("评分", "得分", "打分", "满分", "分数")):
            return True
    # "3D打印" / "2D培养" / "3d培养"
    if u.lower() == "d":
        if after.startswith(("打印", "培养", "支架", "结构", "扫描", "重建", "模型", "成像")):
            return True
        if before.endswith(("2", "3")) or line[start:end].lower() in ("2d", "3d"):
            if after and (after[0] in (" ", "打", "培", "支", "结", "模", "成") or any(k in line[end:end+6].lower() for k in ("culture", "print", "scaffold", "model", "cell"))):
                return True
    # "100 s-1" (shear rate in hydrogel rheology!)
    if u.lower() in ("s", "sec"):
        if after.startswith(("-1", "^-1", "⁻¹")):
            return True
    # "10 m/s", "20 min-1"
    if after.startswith(("-1", "^-1", "⁻¹", "/")):
        return True
    # "D0", "D3" preceded directly by nothing shouldn't match because digits come first,
    # but check temperature like "37°C" or concentration ratios "1:500"
    if before.endswith(":"):
        return True
    return False


def harvest_mentions(line: str) -> List[TemporalMention]:
    """Deterministically extract all temporal mentions from one line in document order."""
    mentions: List[TemporalMention] = []
    used: List[Tuple[int, int]] = []

    # 1. Cycle patterns
    for rx in (_RE_CYCLE_MUL, _RE_CYCLE_ZH, _RE_CYCLE_EN):
        for m in rx.finditer(line):
            sp = m.span()
            if _overlaps(sp, used):
                continue
            cnt = int(m.group(1))
            val = float(m.group(2))
            unit = m.group(3)
            if cnt <= 1 or cnt > 50 or val <= 0:
                continue
            if _is_false_unit_context(line, sp[0], sp[1], unit):
                continue
            mult, ukind = _unit_to_sec_and_kind(unit)
            if mult <= 0:
                continue
            unit_sec = int(round(val * mult))
            total_sec = cnt * unit_sec
            if total_sec < 5:
                continue
            used.append(sp)
            mentions.append(TemporalMention(
                start=sp[0], end=sp[1], raw=m.group(0),
                duration_sec=total_sec, is_overnight=False,
                is_cycle=True, cycle_count=cnt, cycle_unit_sec=unit_sec,
                is_range=False, unit_kind=ukind,
            ))

    # 2. Compound hour + min
    for m in _RE_COMPOUND_HM.finditer(line):
        sp = m.span()
        if _overlaps(sp, used):
            continue
        h_val = float(m.group(1))
        m_val = float(m.group(2))
        total_sec = int(round(h_val * 3600.0 + m_val * 60.0))
        if total_sec <= 0:
            continue
        used.append(sp)
        mentions.append(TemporalMention(
            start=sp[0], end=sp[1], raw=m.group(0),
            duration_sec=total_sec, is_overnight=False,
            is_cycle=False, cycle_count=0, cycle_unit_sec=0,
            is_range=False, unit_kind="hour",
        ))

    # 3. Range durations
    for m in _RE_RANGE_DUR.finditer(line):
        sp = m.span()
        if _overlaps(sp, used):
            continue
        lo = float(m.group(1))
        hi = float(m.group(2))
        unit = m.group(3)
        if lo <= 0 or hi < lo or _is_false_unit_context(line, sp[0], sp[1], unit):
            continue
        mult, ukind = _unit_to_sec_and_kind(unit)
        if mult <= 0:
            continue
        mid_sec = int(round(((lo + hi) * 0.5) * mult))
        if mid_sec < 5:
            continue
        used.append(sp)
        mentions.append(TemporalMention(
            start=sp[0], end=sp[1], raw=m.group(0),
            duration_sec=mid_sec, is_overnight=False,
            is_cycle=False, cycle_count=0, cycle_unit_sec=0,
            is_range=True, unit_kind=ukind,
        ))

    # 4. Single durations
    for m in _RE_SINGLE_DUR.finditer(line):
        sp = m.span()
        if _overlaps(sp, used):
            continue
        val = float(m.group(1))
        unit = m.group(2) or m.group(3) or m.group(4) or ""
        if val <= 0 or not unit:
            continue
        if _is_false_unit_context(line, sp[0], sp[1], unit):
            continue
        mult, ukind = _unit_to_sec_and_kind(unit)
        if mult <= 0:
            continue
        total_sec = int(round(val * mult))
        if total_sec < 5:
            continue
        used.append(sp)
        mentions.append(TemporalMention(
            start=sp[0], end=sp[1], raw=m.group(0),
            duration_sec=total_sec, is_overnight=False,
            is_cycle=False, cycle_count=0, cycle_unit_sec=0,
            is_range=False, unit_kind=ukind,
        ))

    # 5. Chinese colloquial durations
    _colloq_map = {
        "半个小时": (1800, "min"),
        "半小时": (1800, "min"),
        "一刻钟": (900, "min"),
        "半分钟": (30, "sec"),
        "半天": (43200, "hour"),
    }
    for m in _RE_COLLOQUIAL.finditer(line):
        sp = m.span()
        if _overlaps(sp, used):
            continue
        sec, ukind = _colloq_map[m.group(1)]
        used.append(sp)
        mentions.append(TemporalMention(
            start=sp[0], end=sp[1], raw=m.group(0),
            duration_sec=sec, is_overnight=False,
            is_cycle=False, cycle_count=0, cycle_unit_sec=0,
            is_range=False, unit_kind=ukind,
        ))

    # 6. Overnight
    for m in _RE_OVERNIGHT.finditer(line):
        sp = m.span()
        if _overlaps(sp, used):
            continue
        used.append(sp)
        mentions.append(TemporalMention(
            start=sp[0], end=sp[1], raw=m.group(0),
            duration_sec=0, is_overnight=True,
            is_cycle=False, cycle_count=0, cycle_unit_sec=0,
            is_range=False, unit_kind="overnight",
        ))

    mentions.sort(key=lambda x: x.start)
    return mentions


# ---------------------------------------------------------------------------
# Stage 2: Anchor-Centric Directional Feature Extractor (Exact Go Parity!)
# ---------------------------------------------------------------------------

def fnv1a_32(s: str) -> int:
    h = 0x811C9DC5
    for b in s.encode("utf-8"):
        h ^= b
        h = (h * 0x01000193) & 0xFFFFFFFF
    return h


def hash_feature(key: str, buckets: int = HASH_BUCKETS) -> Tuple[int, float]:
    h = fnv1a_32(key)
    bucket = h % buckets
    sign = 1.0 if ((h >> 31) & 1) == 0 else -1.0
    return bucket, sign


def _is_cjk(ch: str) -> bool:
    cp = ord(ch)
    return 0x4E00 <= cp <= 0x9FFF


def _is_ascii_alnum(ch: str) -> bool:
    cp = ord(ch)
    return (0x30 <= cp <= 0x39) or (0x61 <= cp <= 0x7A) or (0x41 <= cp <= 0x5A)


def _strip_clause_left(s: str) -> str:
    # Take text after the last major clause break (, ; . ! ? \n) or English sub-clause joiner (" and ", " then ")
    best = -1
    for sep in (",", ";", "!", "?", "\n"):
        idx = s.rfind(sep)
        if idx > best:
            best = idx
    for joiner in (" and ", " then "):
        idx = s.rfind(joiner)
        if idx >= 0:
            end_j = idx + len(joiner) - 1
            if end_j > best:
                best = end_j
    # Period '.' only if not part of decimal like "37.5" or "0.25"
    for i in range(len(s) - 1, -1, -1):
        if s[i] == ".":
            prev_dig = i > 0 and s[i - 1].isdigit()
            next_dig = i + 1 < len(s) and s[i + 1].isdigit()
            if not (prev_dig and next_dig):
                if i > best:
                    best = i
                break
    return s[best + 1 :] if best >= 0 else s


def _strip_clause_right(s: str) -> str:
    best = len(s)
    for sep in (",", ";", "!", "?", "\n", ")"):
        idx = s.find(sep)
        if 0 <= idx < best:
            best = idx
    for i in range(best):
        if s[i] == ".":
            prev_dig = i > 0 and s[i - 1].isdigit()
            next_dig = i + 1 < len(s) and s[i + 1].isdigit()
            if not (prev_dig and next_dig):
                best = i
                break
    return s[:best]


def _is_inside_parens(norm_line: str, pos: int) -> bool:
    depth = 0
    for ch in norm_line[:pos]:
        if ch == "(":
            depth += 1
        elif ch == ")" and depth > 0:
            depth -= 1
    return depth > 0


def _contains_any(s: str, needles: Tuple[str, ...]) -> bool:
    for n in needles:
        if n in s:
            return True
    return False


_TEMP_NEEDLES = ("°c", "37度", "4度", "25度", "室温", "常温", "冰上", "水浴", "水热", "烘箱", "烤", "on ice", "at rt", "room temp", "temp")
_COLD_STORAGE_NEEDLES = ("-80", "-20", "-196", "4°c", "4度", "冰箱", "液氮", "冻存", "冷藏", "冷冻", "freezer")
_CENTRIFUGE_SHAKER_NEEDLES = ("rpm", "xg", " g ", "离心", "摇床", "振荡", "超声", "涡旋", "磁力搅拌", "搅拌", "centrifug", "shake", "rock", "sonic", "vortex", "stir")
_LIGHT_LASER_NEEDLES = ("uv", "紫外", "蓝光", "405", "365", "808", "660", "nir", "激光", "光照", "光固化", "光交联", "照射", "irradiat", "photocross", "light")
_LIMIT_COMPARATOR_NEEDLES = ("不超过", "勿超", "勿超过", "最多", "不得超过", "小于", "以内", "至多", "至少", "不少于", "大于", "以上", "up to", "within", "no more than", "not exceed", "max ", "at least", "minimum")
_BEFORE_PREP_LEFT_NEEDLES = ("使用前", "临用前", "用前", "实验前", "接种前", "造模前", "加药前", "提前", "预先", "prior to", "before use", "freshly prepared")
_BEFORE_PREP_RIGHT_NEEDLES = ("before use", "before assay", "before lysis", "before seeding", "prior to", "前现配", "前配制", "前预热", "前取出")
_AFTER_FOLLOWUP_LEFT_NEEDLES = ("给药后", "注射后", "处理后", "感染后", "造模后", "术后", "手术后", "转染后", "接种后", "免疫后", "损伤后", "烧伤后", "干预后", "post-", "after injection", "after dosing", "after treatment", "after surgery", "after seeding", "after transfection")
_AFTER_FOLLOWUP_RIGHT_NEEDLES = ("post-treatment", "post-injection", "post-dosing", "post-surgery", "post-infection", "post-seeding", "post-transfection", "post treatment", "post injection", "after injection", "after dosing", "after treatment", "after surgery", "after seeding", "after transfection")
_NOTE_MARKERS = ("注:", "注意:", "注意", "提示:", "备注:", "tips:", "note:", "nb:", "warning:", "caution:")
_STORAGE_VERBS = ("保存", "储存", "存储", "冻存", "存放", "放置于", "避光存", "可存", "置于-80", "置于-20", "置于4°c", "store", "keep at", "kept at", "kept in", "aliquot", "stable")
_WAIT_VERBS = ("孵育", "培养", "静置", "封闭", "透膜", "固定", "消化", "脱色", "浸泡", "溶胀", "交联", "显色", "水浴", "烘干", "干燥", "冻干", "冷冻干燥", "透析", "脱钙", "烤片", "浸染", "脱水", "透明", "摇菌", "平衡", "沉淀", "裂解", "反应", "染色", "杂交", "转膜", "电泳", "退火", "延伸", "煮沸", "变性", "灭菌", "高压", "紫外", "光照", "照射", "洗脱", "孵", "incubat", "cultur", "block", "permeab", "fix", "digest", "stain", "destain", "soak", "swell", "crosslink", "cure", "dry", "lyophiliz", "freeze-dry", "equilibrat", "lyse", "react", "electrophor", "transfer", "boil", "autoclave", "stand", "rest", "settle")
_HANDSON_VERBS = ("加样", "加药", "吹打", "混匀", "称量", "配制", "配液", "涂板", "划线", "接种", "灌胃", "注射", "称重", "取材", "手术", "清创", "解剖", "拍照", "成像", "观察", "读数", "上机", "吸弃", "移液", "分装", "铺板", "换液", "刮取", "研磨", "匀浆", "过滤", "抽滤", "封口", "标记", "贴标", "pipett", "seed", "weigh", "prepar", "inject", "gavage", "harvest", "dissect", "imag", "photograph", "read", "aspirat", "dispens", "aliquot", "mix", "homogeniz", "filter", "label", "plate", "count")
_RIGHT_VALIDITY_WORDS = ("有效", "内使用", "内用完", "内完成", "内上", "内检测", "内读数", "稳定", "过期", "保质", "失效", "可存", "valid", "stable", "shelf", "expire", "usable")
_RIGHT_ACTION_AFTER_HEADS = ("弃", "吸", "洗", "收", "加", "测", "取", "移", "读", "离", "终", "拍", "换", "倒", "滴", "转", "上", "检", "放", "用", "观", "记", "进", "开", "停", "切", "剥", "刮", "染", "封")
_RIGHT_MODIFIER_DE_HEADS = ("的", "后的", "前的", "内的", "之内的", "以上的", "后的细胞", "后细胞", "后上清", "后培养基", "后菌液", "后小鼠", "后组织", "后样品", "后样本")
_EN_PAST_HIST_LEFT = ("cultured for", "grown for", "incubated for", "swollen for", "fixed for", "treated for", "bacteria incubated", "cells incubated", "biofilm grown", "hydrogel swollen")
_EN_MAIN_HARVEST_LEFT = ("harvest", "collect", "wash ", "use ", "take ", "transfer", "aspirat", "from ")


def _extract_tokens(text: str, prefix: str, out: Dict[str, float], weight: float = 1.0) -> None:
    """Extract CJK 1/2/3-grams and ASCII words/bigrams into `out`."""
    cjk_buf: List[str] = []
    ascii_words: List[str] = []
    cur_ascii: List[str] = []

    def flush_cjk() -> None:
        n = len(cjk_buf)
        for i in range(n):
            out[f"{prefix}c1:{cjk_buf[i]}"] = out.get(f"{prefix}c1:{cjk_buf[i]}", 0.0) + weight
            if i + 1 < n:
                bg = cjk_buf[i] + cjk_buf[i + 1]
                out[f"{prefix}c2:{bg}"] = out.get(f"{prefix}c2:{bg}", 0.0) + weight * 1.25
            if i + 2 < n:
                tg = cjk_buf[i] + cjk_buf[i + 1] + cjk_buf[i + 2]
                out[f"{prefix}c3:{tg}"] = out.get(f"{prefix}c3:{tg}", 0.0) + weight * 1.1
        cjk_buf.clear()

    def flush_ascii() -> None:
        if cur_ascii:
            w = "".join(cur_ascii)
            if not w.isdigit() and len(w) >= 2:
                ascii_words.append(w)
            cur_ascii.clear()

    for ch in text:
        if _is_cjk(ch):
            flush_ascii()
            cjk_buf.append(ch)
        elif _is_ascii_alnum(ch):
            flush_cjk()
            cur_ascii.append(ch)
        else:
            flush_cjk()
            flush_ascii()
    flush_cjk()
    flush_ascii()

    for i, w in enumerate(ascii_words):
        out[f"{prefix}w1:{w}"] = out.get(f"{prefix}w1:{w}", 0.0) + weight * 1.15
        if i + 1 < len(ascii_words):
            out[f"{prefix}w2:{w}_{ascii_words[i+1]}"] = out.get(f"{prefix}w2:{w}_{ascii_words[i+1]}", 0.0) + weight * 1.25


def _last_cjk_tail(s: str, max_len: int) -> str:
    chars = [c for c in s if _is_cjk(c)]
    return "".join(chars[-max_len:])


def _first_cjk_head(s: str, max_len: int) -> str:
    chars = [c for c in s if _is_cjk(c)]
    return "".join(chars[:max_len])


def extract_mention_features(
    line: str,
    mention: TemporalMention,
    line_kind: int,
    mention_count_on_line: int,
) -> Tuple[List[Tuple[int, float]], List[float]]:
    """Return (sparse_hashed_pairs, dense_32_vec) for one mention.

    `sparse_hashed_pairs` is L2-normalized over `HASH_BUCKETS`.
    """
    left_all = normalize_for_features(line[: mention.start])
    right_all = normalize_for_features(line[mention.end :])

    left_clause = _strip_clause_left(left_all).strip()
    right_clause = _strip_clause_right(right_all).strip()
    left_near = left_clause[-10:] if len(left_clause) > 10 else left_clause
    left_win = left_clause[-20:] if len(left_clause) > 20 else left_clause
    right_near = right_clause[:8] if len(right_clause) > 8 else right_clause
    right_win = right_clause[:16] if len(right_clause) > 16 else right_clause

    raw_feats: Dict[str, float] = {}
    # Directional left & right n-grams
    _extract_tokens(left_win, "L:", raw_feats, 1.0)
    _extract_tokens(left_near, "LN:", raw_feats, 1.2)
    _extract_tokens(right_win, "R:", raw_feats, 1.0)
    _extract_tokens(right_near, "RN:", raw_feats, 1.25)

    # Boundary cross-feature (crucial for XOR like "培养|后的" vs "孵育|后弃")
    lt2 = _last_cjk_tail(left_near, 2)
    rh2 = _first_cjk_head(right_near, 2)
    rh1 = rh2[:1]
    if lt2 and rh2:
        raw_feats[f"LR:{lt2}|{rh2}"] = 1.6
    if lt2 and rh1:
        raw_feats[f"LR1:{lt2}|{rh1}"] = 1.4
    if not right_clause.strip():
        raw_feats[f"LR_END:{lt2}|$"] = 1.3

    # Unit + left/right cue cross
    raw_feats[f"UK:{mention.unit_kind}"] = 1.0
    if lt2:
        raw_feats[f"UL:{mention.unit_kind}|{lt2}"] = 1.3
    if rh2:
        raw_feats[f"UR:{mention.unit_kind}|{rh2}"] = 1.3
    raw_feats[f"LK:{line_kind}"] = 0.8

    # Hash into signed buckets & L2 normalize
    bucket_acc: Dict[int, float] = {}
    for k, w in raw_feats.items():
        b, sign = hash_feature(k, HASH_BUCKETS)
        bucket_acc[b] = bucket_acc.get(b, 0.0) + sign * w
    norm_sq = sum(v * v for v in bucket_acc.values())
    inv_norm = 1.0 / math.sqrt(norm_sq) if norm_sq > 1e-12 else 1.0
    sparse_pairs = [(b, v * inv_norm) for b, v in sorted(bucket_acc.items()) if abs(v) > 1e-9]

    # 32-dim dense wet-lab structural features
    d = [0.0] * DENSE_DIM
    sec = mention.duration_sec
    if mention.is_overnight:
        d[5] = 1.0
    elif sec < 60:
        d[0] = 1.0
    elif sec <= 5 * 60:
        d[1] = 1.0
    elif sec <= 20 * 60:
        d[2] = 1.0
    elif sec <= 90 * 60:
        d[3] = 1.0
    elif sec <= 6 * 3600:
        d[4] = 1.0
    elif sec <= 24 * 3600:
        d[5] = 1.0
    else:
        d[6] = 1.0

    d[7] = 1.0 if mention.is_overnight else 0.0
    d[8] = 1.0 if mention.is_cycle else 0.0
    d[9] = 1.0 if mention.is_range else 0.0
    d[10] = 1.0 if mention.unit_kind == "day_plus" else 0.0
    d[11] = 1.0 if mention.unit_kind == "sec" else 0.0
    d[12] = 1.0 if line_kind == LINE_KIND_TITLE else 0.0
    d[13] = 1.0 if line_kind in (LINE_KIND_TASK, LINE_KIND_LIST) else 0.0
    d[14] = 1.0 if line_kind == LINE_KIND_QUOTE else 0.0
    d[15] = 1.0 if _is_inside_parens(left_all, len(left_all)) else 0.0
    d[16] = 1.0 if _contains_any(left_all, _NOTE_MARKERS) else 0.0
    d[17] = 1.0 if (_contains_any(left_clause, _TEMP_NEEDLES) or _contains_any(right_near, _TEMP_NEEDLES)) else 0.0
    d[18] = 1.0 if (_contains_any(left_clause, _COLD_STORAGE_NEEDLES) or _contains_any(right_clause, _COLD_STORAGE_NEEDLES)) else 0.0
    d[19] = 1.0 if _contains_any(left_clause, _CENTRIFUGE_SHAKER_NEEDLES) else 0.0
    d[20] = 1.0 if _contains_any(left_clause, _LIGHT_LASER_NEEDLES) else 0.0
    d[21] = 1.0 if (_contains_any(left_near, _LIMIT_COMPARATOR_NEEDLES) or _contains_any(right_near[:4], ("以内", "内", "以上"))) else 0.0
    d[22] = 1.0 if (_contains_any(left_clause, _BEFORE_PREP_LEFT_NEEDLES) or _contains_any(right_clause, _BEFORE_PREP_RIGHT_NEEDLES)) else 0.0
    d[23] = 1.0 if (_contains_any(left_clause, _AFTER_FOLLOWUP_LEFT_NEEDLES) or _contains_any(right_clause, _AFTER_FOLLOWUP_RIGHT_NEEDLES)) else 0.0

    r_strip = right_near.lstrip()
    en_past_mod = _contains_any(left_clause, _EN_PAST_HIST_LEFT) and _contains_any(left_clause, _EN_MAIN_HARVEST_LEFT)
    has_de = (
        any(r_strip.startswith(h) for h in _RIGHT_MODIFIER_DE_HEADS)
        or (r_strip.startswith("后") and len(r_strip) >= 2 and r_strip[1] == "的")
        or _contains_any(right_near, ("的细胞", "的上清", "的菌液", "的样本", "的样品", "的小鼠", "的组织", "摇菌的", "were ", "was "))
        or en_past_mod
    )
    d[24] = 1.0 if has_de else 0.0

    has_act_after = (
        r_strip.startswith("后") and len(r_strip) >= 2 and r_strip[1] in _RIGHT_ACTION_AFTER_HEADS
    ) or r_strip.startswith(("then ", "and then "))
    d[25] = 1.0 if has_act_after else 0.0

    d[26] = 1.0 if _contains_any(right_clause, _RIGHT_VALIDITY_WORDS) else 0.0
    d[27] = 1.0 if (_contains_any(left_clause, _STORAGE_VERBS) or _contains_any(right_clause, _STORAGE_VERBS)) else 0.0
    d[28] = 1.0 if (_contains_any(left_clause, _WAIT_VERBS) or _contains_any(right_near, _WAIT_VERBS)) else 0.0
    d[29] = 1.0 if _contains_any(left_clause, _HANDSON_VERBS) else 0.0
    d[30] = 1.0 if len(right_clause.strip()) <= 1 else 0.0
    d[31] = 1.0 if mention_count_on_line > 1 else 0.0

    return sparse_pairs, d
