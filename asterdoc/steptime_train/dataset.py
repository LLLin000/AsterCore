"""Bilingual wet-lab temporal mention dataset generator + hand-authored zero-leakage
blind test suite for `step-time-kb-v1.0.0`.

Each sample is a `(line, line_kind, mention_index_in_harvest, role, anchor, group_id, domain)`
record verified against `features.harvest_mentions(line)` so training labels align
100% with the exact runtime harvester.
"""
from __future__ import annotations

import random
from dataclasses import dataclass
from typing import Dict, List, Sequence, Tuple

from features import (
    ANCHOR_LABELS,
    LINE_KIND_LIST,
    LINE_KIND_PROSE,
    LINE_KIND_QUOTE,
    LINE_KIND_TASK,
    LINE_KIND_TITLE,
    ROLE_LABELS,
    harvest_mentions,
)

ROLE_TO_ID = {name: i for i, name in enumerate(ROLE_LABELS)}
ANCHOR_TO_ID = {name: i for i, name in enumerate(ANCHOR_LABELS)}


@dataclass
class MentionSample:
    line: str
    line_kind: int
    mention_idx: int
    mention_raw: str
    role: int
    anchor: int
    group_id: str
    domain: str
    split: str = "train"  # "train" | "val" | "test" | "blind"


def _add_labeled_line(
    out: List[MentionSample],
    line: str,
    line_kind: int,
    labels: Sequence[Tuple[str, str]],
    group_id: str,
    domain: str,
    split: str = "train",
) -> None:
    mentions = harvest_mentions(line)
    if len(mentions) != len(labels):
        raise ValueError(
            f"Harvester mismatch on line={line!r}: got {len(mentions)} "
            f"({[m.raw for m in mentions]}), expected {len(labels)}"
        )
    for idx, (m, (role_s, anchor_s)) in enumerate(zip(mentions, labels)):
        out.append(MentionSample(
            line=line,
            line_kind=line_kind,
            mention_idx=idx,
            mention_raw=m.raw,
            role=ROLE_TO_ID[role_s],
            anchor=ANCHOR_TO_ID[anchor_s],
            group_id=group_id,
            domain=domain,
            split=split,
        ))


def build_grouped_corpus(seed: int = 20261228) -> List[MentionSample]:
    """Generate ~2,600+ diverse wet-lab mention samples across 6 domains and 40+ distinct
    protocol-template groups so train/val/test splits have zero template leakage.
    """
    rng = random.Random(seed)
    samples: List[MentionSample] = []

    def pick_line_kind(allow_title: bool = True) -> Tuple[str, int]:
        r = rng.random()
        if allow_title and r < 0.14:
            return "### ", LINE_KIND_TITLE
        if r < 0.62:
            return "- [ ] ", LINE_KIND_TASK
        if r < 0.80:
            return "- ", LINE_KIND_LIST
        return "", LINE_KIND_PROSE

    # =========================================================================
    # GROUP FAMILY 1: Active WAIT steps across 6 domains (ZH & EN & mixed)
    # =========================================================================
    wait_templates = [
        # (group_id, domain, templates, durations)
        ("w_cell_incub", "cell", [
            "置于 37°C 5% CO2 培养箱孵育 {t}",
            "37°C 贴壁培养 {t}",
            "加入 CCK-8 试剂后 37°C 避光孵育 {t}",
            "加入 0.25% 胰酶，37°C 消化 {t}",
            "转染复合物室温静置 {t} 后滴加",
            "无血清培养基饥饿处理 {t}",
            "37°C 5% CO2 条件下继续培养 {t}",
            "细胞板于培养箱内平衡 {t}",
        ], ["2 min", "3 min", "5 min", "15 min", "30 min", "1 h", "2 h", "4 h", "6 h", "12 h", "24 h", "48 h", "半小时"]),

        ("w_cell_centrifuge", "cell", [
            "300×g 室温离心 {t} 收集细胞沉淀",
            "1000 rpm 离心 {t}，弃去上清",
            "4°C 12000 rpm 离心 {t} 去除碎片",
            "冰上裂解 {t}，其间轻弹混匀",
            "4% 多聚甲醛室温固定 {t}",
            "0.1% Triton X-100 室温透膜 {t}",
            "DAPI 室温避光染核 {t}",
        ], ["3 min", "5 min", "10 min", "15 min", "20 min", "30 min"]),

        ("w_mol_wb_elisa", "molecular", [
            "5% 脱脂牛奶室温摇床封闭 {t}",
            "5% BSA 室温封闭 {t}",
            "一抗 37°C 摇床孵育 {t}",
            "HRP 标记二抗室温避光孵育 {t}",
            "TMB 显色液室温避光显色 {t}",
            "SDS-PAGE 80V 浓缩胶电泳 {t}",
            "100V 恒压湿转膜 {t}",
            "95°C 金属浴煮沸变性 {t}",
            "考马斯亮蓝摇床染色 {t}",
            "脱色液轻摇脱色 {t}",
        ], ["10 min", "15 min", "20 min", "30 min", "45 min", "1 h", "1.5 h", "2 h", "90 min", "1h30m", "半小时"]),

        ("w_micro_biofilm", "micro_biofilm", [
            "37°C 200 rpm 摇床扩增培养 {t}",
            "37°C 静置培养 {t} 形成成熟生物膜",
            "0.1% 结晶紫室温染色 {t}",
            "33% 冰醋酸室温溶解脱色 {t}",
            "Live/Dead 荧光染料避光孵育 {t}",
            "121°C 高压蒸汽灭菌 {t}",
            "37°C 恒温培养箱倒置培养 {t}",
            "紫外灯照射超净台灭菌 {t}",
        ], ["15 min", "20 min", "30 min", "1 h", "2 h", "4 h", "12 h", "16 h", "24 h", "48 h"]),

        ("w_hydrogel_mat_1", "biomaterials_hydrogel", [
            "60°C 水浴磁力搅拌溶解 GelMA {t}",
            "PBS 缓冲液中 37°C 浸泡溶胀 {t}",
            "室温静置交联成胶 {t}",
            "冷冻干燥机真空冻干 {t}",
            "超声水浴脱气消泡 {t}",
            "室温避光聚合反应 {t}",
        ], ["10 min", "15 min", "30 min", "1 h", "2 h", "4 h", "12 h", "24 h", "48 h", "半小时"]),

        ("w_hydrogel_mat_2", "biomaterials_hydrogel", [
            "37°C 摇床体外释药平衡 {t}",
            "真空烘箱 60°C 干燥 {t}",
            "37°C 酶解液中降解孵育 {t}",
            "去离子水中持续透析 {t}",
            "室温静置脱水固化 {t}",
        ], ["15 min", "30 min", "1 h", "2 h", "6 h", "12 h", "24 h", "48 h"]),

        ("w_prefix_dur_zh", "cell", [
            "{t} 37°C 水浴预热平衡",
            "{t} 室温摇床封闭后弃液",
            "{t} 冰上裂解随后离心",
            "{t} 室温静置显色",
            "{t} 紫外照射灭菌",
        ], ["10 min", "15 min", "30 min", "1 h", "半小时", "一刻钟"]),

        ("w_animal_tissue", "animal", [
            "4% PFA 室温固定组织标本 {t}",
            "EDTA 脱钙液室温摇床脱钙 {t}",
            "60°C 烤片机烘烤石蜡切片 {t}",
            "苏木素染液室温浸染 {t}",
            "伊红染液染色 {t}",
            "梯度乙醇脱水每级浸泡 {t}",
            "二甲苯透明浸泡 {t}",
            "血清室温静置析出 {t}",
            "4°C 3000 rpm 离心 {t} 分离血清",
        ], ["3 min", "5 min", "10 min", "15 min", "30 min", "1 h", "2 h", "24 h", "48 h", "7 天"]),

        ("w_en_protocol_1", "molecular", [
            "Incubate at 37°C for {t}",
            "Block with 5% BSA for {t} at RT",
            "Centrifuge at 12000 rpm for {t} at 4°C",
            "Fix cells with 4% PFA for {t}",
            "Shake gently on orbital shaker for {t}",
            "Digest with trypsin at 37°C for {t}",
            "Lyophilize hydrogel samples for {t}",
        ], ["2 min", "5 min", "10 min", "15 min", "20 min", "30 min", "45 min", "1 h", "2 h", "24 h", "48 h"]),

        ("w_en_protocol_2", "micro_biofilm", [
            "Stain biofilm with crystal violet for {t}",
            "Sonicate in water bath for {t}",
            "Equilibrate hydrogel in PBS for {t}",
            "Dry plates in incubator for {t}",
            "Autoclave media at 121°C for {t}",
        ], ["5 min", "10 min", "15 min", "20 min", "30 min", "1 h", "2 h", "24 h"]),

        ("w_range_wait", "cell", [
            "37°C 孵育 {t}，观察显色变化",
            "胰酶消化 {t} 至细胞变圆",
            "室温静置 {t} 使其充分沉淀",
            "冰上裂解 {t}",
            "Incubate for {t} at room temperature",
            "摇床封闭 {t}",
        ], ["2-3 min", "5-10 min", "10-15 min", "15-20 min", "30-45 min", "1-2 h", "1~2 小时"]),
    ]

    for gid, dom, tpls, durs in wait_templates:
        for _ in range(len(tpls) * 8):
            tpl = rng.choice(tpls)
            dur = rng.choice(durs)
            pref, lk = pick_line_kind(allow_title=True)
            line = pref + tpl.format(t=dur)
            _add_labeled_line(samples, line, lk, [("wait", "step_duration")], gid, dom)

    # =========================================================================
    # GROUP FAMILY 2: Active HANDS_ON steps across 6 domains (ZH & EN)
    # =========================================================================
    handson_templates = [
        ("h_cell_bench", "cell", [
            "逐孔加样与梯度稀释，预计操作 {t}",
            "血球计数板计数并铺 96 孔板，约 {t}",
            "轻柔吹打混匀并分装至 6 孔板，耗时 {t}",
            "吸弃旧培养基并用 PBS 漂洗换液，操作 {t}",
            "划痕制作并显微拍摄基准图，约 {t}",
            "上流式细胞仪检测各管样本，耗时 {t}",
            "酶标仪 450 nm 读数并导出数据，约 {t}",
            "配制系列浓度药物工作液，耗时 {t}",
        ], ["5 min", "10 min", "15 min", "20 min", "25 min", "30 min", "40 min", "45 min", "1 h", "一刻钟", "半小时"]),

        ("h_hydrogel_uv", "biomaterials_hydrogel", [
            "405 nm 蓝光手持照射光交联 {t}",
            "365 nm 紫外灯近距离照射固化 {t}",
            "808 nm 近红外激光 1.5 W/cm² 照射 {t}",
            "称量 GelMA 与 LAP 光引发剂并配液，耗时 {t}",
            "注射器逐孔挤出成型并修整样品，约 {t}",
            "流变仪频率扫描与应变扫描上机测试 {t}",
            "万能试验机压缩模量测试，耗时 {t}",
            "涡旋振荡器剧烈涡旋混匀 {t}",
        ], ["20 s", "30 s", "45 s", "60 s", "90 s", "2 min", "3 min", "5 min", "10 min", "15 min", "30 min", "45 min"]),

        ("h_animal_ops", "animal", [
            "小鼠逐只称重、耳标核对与记录，耗时 {t}",
            "腹腔注射麻醉并背部备皮消毒，约 {t}",
            "建立背部全层皮肤缺损创面模型并贴敷水凝胶，耗时 {t}",
            "小鼠尾静脉注射给药（n=24），操作 {t}",
            "灌胃针逐笼灌胃给药，预计 {t}",
            "麻醉后摘眼球采血并颈椎脱臼取材，耗时 {t}",
            "创面拍照测量面积并更换敷料，约 {t}",
            "IVIS 活体荧光成像逐组扫描，耗时 {t}",
        ], ["15 min", "20 min", "30 min", "40 min", "45 min", "1 h", "1.5 h", "2 h", "半小时"]),

        ("h_micro_ops", "micro_biofilm", [
            "梯度稀释菌液并涂布 LB 琼脂平板，耗时 {t}",
            "挑取单克隆菌落并调节 0.5 麦氏浊度，约 {t}",
            "96 孔板倍比稀释加药测 MIC，操作 {t}",
            "菌落计数并拍照记录抑菌圈直径，约 {t}",
            "刮取生物膜并吹打分散菌悬液，操作 {t}",
        ], ["10 min", "15 min", "20 min", "30 min", "40 min", "45 min"]),

        ("h_mol_prep", "molecular", [
            "按配方配制 SDS-PAGE 分离胶与浓缩胶，约 {t}",
            "蛋白样品 BCA 定量加样与排板，操作 {t}",
            "上样至凝胶泳道并接通电源，耗时 {t}",
            "配制 qPCR 反应体系并加样至 384 孔板，约 {t}",
            "激光共聚焦显微镜逐孔采图，耗时 {t}",
            "超净台内无菌抽滤除菌并分装，约 {t}",
            "研磨液氮速冻组织并加入 Trizol 匀浆，耗时 {t}",
        ], ["10 min", "15 min", "20 min", "25 min", "30 min", "45 min", "1 h", "1.5 h"]),

        ("h_en_bench_1", "cell", [
            "Pipette serial dilutions into 96-well plate for {t}",
            "Weigh reagents and prepare stock buffer for {t}",
            "Seed cells across 3 plates, taking {t}",
            "Irradiate GelMA hydrogel with 405 nm UV light for {t}",
            "Vortex vigorously for {t} to homogenize",
        ], ["30 s", "60 s", "2 min", "10 min", "15 min", "20 min", "30 min", "45 min", "1 h"]),

        ("h_en_bench_2", "animal", [
            "Harvest wound tissues and photograph for {t}",
            "Acquire fluorescence microscopy images for {t}",
            "Measure OD450 on microplate reader for {t}",
            "Inject drug intravenously across cages, taking {t}",
        ], ["10 min", "15 min", "20 min", "30 min", "45 min", "1 h"]),
    ]

    for gid, dom, tpls, durs in handson_templates:
        for _ in range(len(tpls) * 8):
            tpl = rng.choice(tpls)
            dur = rng.choice(durs)
            pref, lk = pick_line_kind(allow_title=True)
            line = pref + tpl.format(t=dur)
            _add_labeled_line(samples, line, lk, [("hands_on", "step_duration")], gid, dom)

    # =========================================================================
    # GROUP FAMILY 3: CYCLE steps (3x5 min, 洗3次每次5min, 3 cycles of 5 min)
    # =========================================================================
    cycle_templates = [
        ("c_wash_zh", "molecular", [
            "PBST 室温摇床漂洗 {t}",
            "PBS 轻柔洗涤 {t}",
            "TBST 摇床洗膜 {t}",
            "去离子水浸泡换洗 {t}",
            "超声 37°C 清洗 {t}",
            "冻融循环处理 {t}",
            "PBS 冲洗生物膜 {t}",
            "脱色液摇洗 {t}",
        ], ["3×5 min", "3x5min", "3 × 10 min", "5×3 min", "4×5 分钟", "3 次，每次 5 min", "3 次, 每次 10 分钟", "3 轮每轮 5 min", "5 遍每次 3 min"]),

        ("c_wash_en_1", "molecular", [
            "Wash membrane with TBST {t}",
            "Rinse wells gently with PBS {t}",
            "Perform freeze-thaw {t}",
        ], ["3x5 min", "3×10 min", "3 cycles of 5 min", "4 times of 5 min"]),

        ("c_wash_en_2", "animal", [
            "Wash slides in PBS buffer {t}",
            "Rinse biofilm wells {t}",
            "Alternate hot-cold baths {t}",
        ], ["3x5 min", "3 cycles of 5 min", "3 rounds of 10 min", "5x3 min"]),
    ]

    for gid, dom, tpls, durs in cycle_templates:
        for _ in range(len(tpls) * 10):
            tpl = rng.choice(tpls)
            dur = rng.choice(durs)
            pref, lk = pick_line_kind(allow_title=True)
            line = pref + tpl.format(t=dur)
            _add_labeled_line(samples, line, lk, [("cycle", "step_duration")], gid, dom)

    # =========================================================================
    # GROUP FAMILY 4: OVERNIGHT WAIT (wait + overnight_wait)
    # =========================================================================
    overnight_templates = [
        ("on_train", "molecular", [
            "一抗 4°C 摇床孵育 {t}",
            "37°C 培养箱静置培养 {t}",
            "4% PFA 4°C 固定组织 {t}",
            "4°C 避光包被抗原 {t}",
            "37°C 200 rpm 摇菌 {t}",
            "Incubate primary antibody at 4°C {t}",
            "Culture bacteria at 37°C {t}",
        ], ["过夜", "整夜", "overnight", "O/N"]),

        ("on_test", "biomaterials_hydrogel", [
            "GelMA 预聚液 4°C 避光溶胀 {t}",
            "透析袋去离子水中透析 {t}",
            "Coat 96-well ELISA plate {t} at 4°C",
            "4°C 静置脱泡 {t}",
        ], ["过夜", "整夜", "overnight", "O/N"]),
    ]

    for gid, dom, tpls, durs in overnight_templates:
        for _ in range(len(tpls) * 10):
            tpl = rng.choice(tpls)
            dur = rng.choice(durs)
            pref, lk = pick_line_kind(allow_title=True)
            line = pref + tpl.format(t=dur)
            _add_labeled_line(samples, line, lk, [("wait", "overnight_wait")], gid, dom)

    # =========================================================================
    # GROUP FAMILY 5: HARD NEGATIVE 1 — Sample History / Pre-culture Modifiers
    # =========================================================================
    history_templates = [
        ("neg_hist_cell", "cell", [
            "取培养 {t} 后的细胞上清用于 ELISA 检测",
            "收集培养 {t} 后的 L929 细胞，吸弃培养基",
            "取出贴壁 {t} 后的 96 孔板，弃去旧液",
            "收集转染 {t} 后的细胞沉淀提取总蛋白",
            "取饥饿处理 {t} 后的细胞进行划痕拍照",
            "弃去孵育 {t} 后的旧培养液，换新鲜完全培养基",
            "将复苏 {t} 后的细胞传代至 T75 培养瓶",
            "对刺激 {t} 后的巨噬细胞收集培养上清",
            "取 {t} 摇菌的菌液稀释至 OD600=0.1",
        ], ["12 h", "24 h", "48 h", "72 h", "2 h", "4 h", "过夜", "3 天"]),

        ("neg_hist_en_1", "cell", [
            "Harvest cells cultured for {t} before lysis",
            "Collect supernatant from cells incubated for {t}",
            "Use bacteria grown for {t} to prepare suspension",
            "Wash hydrogel swollen for {t} in PBS",
        ], ["6 h", "12 h", "24 h", "48 h", "72 h", "overnight"]),

        ("neg_hist_micro_mat", "micro_biofilm", [
            "取摇菌 {t} 后的对数期 MRSA 菌液稀释至 OD600=0.1",
            "对成膜 {t} 后的生物膜孔板轻吸上清",
            "取出溶胀 {t} 后的水凝胶圆片擦干表面水分称重",
            "取冻干 {t} 后的海绵支架切片喷金",
            "收集共培养 {t} 后的上清测抗菌率",
            "将固定 {t} 后的创面皮肤标本转入 70% 乙醇",
            "Collect supernatant from biofilm grown for {t}",
            "Take mice treated for {t} for imaging",
        ], ["6 h", "12 h", "16 h", "24 h", "48 h", "72 h", "过夜", "overnight", "7 天"]),
    ]

    for gid, dom, tpls, durs in history_templates:
        for _ in range(len(tpls) * 9):
            tpl = rng.choice(tpls)
            dur = rng.choice(durs)
            pref, lk = pick_line_kind(allow_title=False)
            line = pref + tpl.format(t=dur)
            _add_labeled_line(samples, line, lk, [("ignore", "noise")], gid, dom)

    # =========================================================================
    # GROUP FAMILY 6: HARD NEGATIVE 2 — Reagent Shelf-Life / Storage / Pre-prep
    # =========================================================================
    storage_templates = [
        ("neg_shelf_zh", "chem_prep", [
            "分装后置于 -80°C 冻存，可保存 {t}",
            "剩余工作液 4°C 避光保存不超过 {t}",
            "配制好的抗体稀释液 4°C 可稳定保存 {t}",
            "-20°C 冻存 {t} 内有效，避免反复冻融",
            "母液于 -20°C 储存，保质期 {t}",
            "使用前 {t} 现配新鲜缓冲液",
            "临用前 {t} 将试剂取出平衡至室温",
            "实验前 {t} 预热培养基与胰酶",
            "GelMA 溶液配好后 4°C 避光存放不超过 {t}",
            "显色底物避光保存，配制后 {t} 内用完",
            "未用完的裂解液 -20°C 可存 {t}",
            "切片室温干燥保存不超过 {t}",
            "染色后需在 {t} 内上机检测",
        ], ["30 min", "1 h", "2 h", "24 h", "48 h", "3 天", "7 天", "14 天", "2 周", "1 个月", "6 个月", "1 年"]),

        ("neg_shelf_en_1", "chem_prep", [
            "Store aliquots at -80°C for up to {t}",
            "Keep working solution at 4°C, stable for {t}",
            "Prepare fresh buffer {t} before use",
            "Thaw stock solution {t} before assay",
            "Use freshly prepared reagent within {t}",
        ], ["30 min", "1 h", "2 h", "24 h", "7 days", "2 weeks", "3 months", "6 months"]),

        ("neg_shelf_en_2", "chem_prep", [
            "Samples can be stored at -20°C for {t}",
            "Valid for {t} when kept in the dark at 4°C",
            "Mix working dye {t} prior to staining",
            "Discard unused aliquot after {t} at 4°C",
        ], ["30 min", "1 h", "2 h", "24 h", "7 days", "2 weeks", "6 months"]),
    ]

    for gid, dom, tpls, durs in storage_templates:
        for _ in range(len(tpls) * 9):
            tpl = rng.choice(tpls)
            dur = rng.choice(durs)
            pref, lk = pick_line_kind(allow_title=False)
            line = pref + tpl.format(t=dur)
            _add_labeled_line(samples, line, lk, [("ignore", "noise")], gid, dom)

    # =========================================================================
    # GROUP FAMILY 7: HARD NEGATIVE 3 — Follow-up Timepoint Offsets
    # =========================================================================
    followup_templates = [
        ("neg_followup_animal", "animal", [
            "给药后 {t} 处死小鼠收集血清与创面组织",
            "尾静脉注射后 {t} 进行 IVIS 活体荧光成像",
            "造模后 {t} 拍摄创面愈合照片并称重",
            "术后 {t} 检查敷料贴合情况并记录体重",
            "感染后 {t} 采血测定炎症因子水平",
            "处理后 {t} 评估肿瘤体积变化",
            "给药后 {t} 观察小鼠精神状态与存活率",
            "免疫后 {t} 摘眼球取血检测抗体滴度",
        ], ["2 h", "4 h", "6 h", "12 h", "24 h", "48 h", "72 h", "3 天", "7 天", "14 天", "21 天"]),

        ("neg_followup_en_1", "animal", [
            "At {t} post-treatment, measure cell viability",
            "At {t} post-injection, collect serum samples",
            "Observe wound closure {t} after surgery",
            "Harvest organs {t} after dosing",
            "Image tumors {t} post-dosing",
        ], ["4 h", "6 h", "12 h", "24 h", "48 h", "72 h", "3 days", "7 days", "14 days"]),

        ("neg_followup_cell_en_2", "cell", [
            "转染后 {t} 荧光显微镜观察 GFP 表达效率",
            "加药处理后 {t} 检测细胞存活率",
            "接种后 {t} 更换含药培养基",
            "After injection {t}, harvest liver and spleen",
            "Collect blood samples {t} after injection",
            "Check fluorescence {t} post-transfection",
        ], ["6 h", "12 h", "24 h", "48 h", "72 h", "3 days", "7 days", "14 days"]),
    ]

    for gid, dom, tpls, durs in followup_templates:
        for _ in range(len(tpls) * 9):
            tpl = rng.choice(tpls)
            dur = rng.choice(durs)
            pref, lk = pick_line_kind(allow_title=False)
            line = pref + tpl.format(t=dur)
            _add_labeled_line(samples, line, lk, [("ignore", "followup_offset")], gid, dom)

    # =========================================================================
    # GROUP FAMILY 8: HARD NEGATIVE 4 — Notes, Cautions & Parenthetical Limits
    # =========================================================================
    caution_templates = [
        ("neg_note_quote_train", "chem_prep", [
            "> 注意：胰酶消化时间勿超过 {t}，否则细胞易成团受损",
            "> 提示：TMB 显色切勿超过 {t}，避免本底过高",
            "> Note: Do not exceed {t} during trypsinization",
            "注意：加样后须在 {t} 内完成酶标仪读数",
            "提示：光照固化不超过 {t}，防止温度骤升",
        ], ["2 min", "3 min", "5 min", "10 min", "15 min", "20 min", "30 min", "1 h", "2 h"]),

        ("neg_note_quote_val", "chem_prep", [
            "> 备注：样品在冰上最多放置 {t}，超时请重测",
            "> Warning: Avoid exposing GelMA to UV for more than {t}",
            "注：配好的工作液须在 {t} 内使用完毕",
        ], ["2 min", "5 min", "10 min", "15 min", "30 min", "1 h", "2 h"]),
    ]

    for gid, dom, tpls, durs in caution_templates:
        for _ in range(len(tpls) * 9):
            tpl = rng.choice(tpls)
            dur = rng.choice(durs)
            lk = LINE_KIND_QUOTE if tpl.startswith(">") else LINE_KIND_PROSE
            line = tpl.format(t=dur)
            _add_labeled_line(samples, line, lk, [("ignore", "noise")], gid, dom)

    # =========================================================================
    # GROUP FAMILY 9: MULTI-MENTION REAL-WORLD LINES (2-3 mentions in ONE line!)
    # =========================================================================
    multi_templates = [
        ("m_hist_plus_wait", "cell", [
            "取培养 {t1} 后的细胞上清，加底物后 37°C 孵育 {t2}",
            "收集培养 {t1} 后的细胞，胰酶 37°C 消化 {t2}",
            "对成膜 {t1} 后的生物膜用结晶紫室温染色 {t2}",
            "取出溶胀 {t1} 后的水凝胶，真空烘箱干燥 {t2}",
            "Harvest cells cultured for {t1}, then fix with PFA for {t2}",
        ], [("ignore", "noise"), ("wait", "step_duration")], [
            ("24 h", "15 min"), ("48 h", "2 h"), ("48 h", "3 min"), ("72 h", "30 min"),
            ("24 h", "20 min"), ("16 h", "1 h"), ("过夜", "10 min"),
        ]),

        ("m_wait_plus_caution", "molecular", [
            "室温避光显色 {t1}（勿超过 {t2}，否则背景偏高）",
            "37°C 胰酶消化 {t1}（消化时间不超过 {t2}）",
            "405 nm 蓝光照射交联 {t1}（光照勿超 {t2}）",
            "Incubate substrate at RT for {t1} (do not exceed {t2})",
        ], [("wait", "step_duration"), ("ignore", "noise")], [
            ("10 min", "15 min"), ("2 min", "5 min"), ("30 s", "60 s"), ("15 min", "25 min"),
            ("20 min", "30 min"), ("1 h", "2 h"),
        ]),

        ("m_wait_plus_storage", "molecular", [
            "37°C 孵育 {t1}，剩余蛋白样品 -80°C 可保存 {t2}",
            "4°C 12000 rpm 离心 {t1}，上清分装 -20°C 保存 {t2}",
            "室温静置 {t1} 析出血清，4°C 可稳定存放 {t2}",
            "Centrifuge at 3000 rpm for {t1}, then store serum at -80°C for {t2}",
        ], [("wait", "step_duration"), ("ignore", "noise")], [
            ("2 h", "6 个月"), ("10 min", "7 天"), ("30 min", "3 天"), ("15 min", "2 周"), ("5 min", "1 年"),
        ]),

        ("m_handson_plus_wait", "cell", [
            "逐孔加药操作 {t1}，随后置于 37°C 孵育 {t2}",
            "吹打混匀并接种铺板 {t1}，放入培养箱贴壁培养 {t2}",
            "称量并配制水凝胶预聚液 {t1}，60°C 水浴溶解 {t2}",
            "Pipette samples for {t1}, then incubate at 37°C for {t2}",
        ], [("hands_on", "step_duration"), ("wait", "step_duration")], [
            ("15 min", "2 h"), ("20 min", "4 h"), ("10 min", "30 min"), ("25 min", "1 h"), ("30 min", "24 h"),
        ]),

        ("m_wait_plus_wait", "cell", [
            "37°C 胰酶消化 {t1}，终止后 300×g 离心 {t2}",
            "4% PFA 室温固定 {t1}，0.1% Triton 透膜 {t2}",
            "95°C 煮沸变性 {t1}，冰上冷却静置 {t2}",
            "5% BSA 封闭 {t1}，随后加一抗 37°C 孵育 {t2}",
        ], [("wait", "step_duration"), ("wait", "step_duration")], [
            ("2 min", "5 min"), ("15 min", "10 min"), ("5 min", "5 min"), ("1 h", "2 h"), ("30 min", "45 min"),
        ]),

        ("m_overnight_plus_cycle", "molecular", [
            "一抗 4°C 孵育 {t1}，次日 PBST 摇洗 {t2}",
            "4°C 包被 {t1} 后，PBS 洗板 {t2}",
            "Incubate antibody {t1} at 4°C, then wash with TBST {t2}",
        ], [("wait", "overnight_wait"), ("cycle", "step_duration")], [
            ("过夜", "3×5 min"), ("过夜", "3 次，每次 5 min"), ("overnight", "3x5 min"), ("O/N", "4×5 min"),
        ]),

        ("m_handson_plus_followup", "animal", [
            "尾静脉注射给药操作 {t1}，给药后 {t2} 处死取材",
            "背部建立创面并敷贴水凝胶耗时 {t1}，术后 {t2} 拍照记录",
            "完成各组灌胃给药 {t1}，给药后 {t2} 采血测药代",
            "Inject mice for {t1}, harvest organs {t2} after injection",
        ], [("hands_on", "step_duration"), ("ignore", "followup_offset")], [
            ("30 min", "24 h"), ("45 min", "7 天"), ("20 min", "4 h"), ("1 h", "14 天"), ("15 min", "48 h"),
        ]),

        ("m_triple_complex", "molecular", [
            "取培养 {t1} 后的细胞上清，加一抗 37°C 孵育 {t2}，4°C 可保存 {t3}",
            "收集孵育 {t1} 后的菌液，12000 rpm 离心 {t2}（注意勿超 {t3}）",
        ], [("ignore", "noise"), ("wait", "step_duration"), ("ignore", "noise")], [
            ("48 h", "2 h", "7 天"), ("24 h", "10 min", "15 min"), ("16 h", "30 min", "3 天"),
            ("72 h", "1 h", "2 周"), ("12 h", "15 min", "20 min"),
        ]),
    ]

    for gid, dom, tpls, lbls, durs_list in multi_templates:
        for tpl in tpls:
            for dtup in durs_list:
                pref, lk = pick_line_kind(allow_title=False)
                fmt = {f"t{i+1}": v for i, v in enumerate(dtup)}
                line = pref + tpl.format(**fmt)
                _add_labeled_line(samples, line, lk, lbls, gid, dom)

    for d1, d2, d3 in [("24 h", "3×5 min", "7 天"), ("48 h", "3x5min", "3 天"), ("16 h", "3 次，每次 5 min", "2 周")]:
        line = f"- [ ] 对成膜 {d1} 后的孔板用 PBS 洗 {d2}，剩余试剂 4°C 保存 {d3}"
        _add_labeled_line(
            samples, line, LINE_KIND_TASK,
            [("ignore", "noise"), ("cycle", "step_duration"), ("ignore", "noise")],
            "m_triple_cycle", "micro_biofilm",
        )

    # =========================================================================
    # GROUP-AWARE SPLIT (ZERO TEMPLATE LEAKAGE across train / val / test!)
    # =========================================================================
    test_groups = {
        "w_hydrogel_mat_2",
        "w_en_protocol_2",
        "w_range_wait",
        "h_micro_ops",
        "h_en_bench_2",
        "c_wash_en_2",
        "on_test",
        "neg_hist_micro_mat",
        "neg_shelf_en_2",
        "neg_followup_cell_en_2",
        "m_wait_plus_storage",
        "m_handson_plus_followup",
        "m_triple_cycle",
    }
    val_groups = {
        "w_cell_centrifuge",
        "h_mol_prep",
        "neg_note_quote_val",
        "m_wait_plus_caution",
    }
    for s in samples:
        if s.group_id in test_groups:
            s.split = "test"
        elif s.group_id in val_groups:
            s.split = "val"
        else:
            s.split = "train"
    return samples


def build_unseen_blind_suite() -> List[MentionSample]:
    """100% hand-authored, messy real-researcher lab notes across all 6 wet-lab domains.
    NEVER used in training or threshold tuning — pure out-of-distribution stress benchmark!
    """
    raw_cases: List[Tuple[str, int, List[Tuple[str, str]], str]] = [
        # --- Hydrogel & Photocrosslinking & Photothermal ---
        ("### GelMA 光交联成胶 45 s", LINE_KIND_TITLE, [("hands_on", "step_duration")], "biomaterials_hydrogel"),
        ("- [ ] 405 nm 蓝光照射 30 s 固化成型，室温平衡 10 min", LINE_KIND_TASK, [("hands_on", "step_duration"), ("wait", "step_duration")], "biomaterials_hydrogel"),
        ("- [ ] 808 nm NIR 激光 1.5 W/cm² 照射 5 min，红外热像仪实时测温", LINE_KIND_TASK, [("hands_on", "step_duration")], "biomaterials_hydrogel"),
        ("- [ ] 37°C PBS 溶胀 24 h（溶胀平衡后弃去多余液）", LINE_KIND_TASK, [("wait", "step_duration")], "biomaterials_hydrogel"),
        ("- [ ] 取溶胀 24 h 后的 GelMA 水凝胶擦干称湿重", LINE_KIND_TASK, [("ignore", "noise")], "biomaterials_hydrogel"),
        ("- [ ] 冻干机真空冻干 48 h 得海绵骨架", LINE_KIND_TASK, [("wait", "step_duration")], "biomaterials_hydrogel"),
        ("- [ ] 配制好的 LAP 光引发剂溶液 4°C 避光可存 2 周", LINE_KIND_TASK, [("ignore", "noise")], "biomaterials_hydrogel"),
        ("- [ ] 紫外交联 60 s（切勿超过 2 min 以防细胞光毒性）", LINE_KIND_TASK, [("hands_on", "step_duration"), ("ignore", "noise")], "biomaterials_hydrogel"),

        # --- Biofilm & Antibacterial MIC/MBC ---
        ("### MRSA 生物膜结晶紫染色", LINE_KIND_TITLE, [], "micro_biofilm"),
        ("- [ ] 吸弃培养 24 h 后的生物膜上清，PBS 轻洗 3×5 min", LINE_KIND_TASK, [("ignore", "noise"), ("cycle", "step_duration")], "micro_biofilm"),
        ("- [ ] 0.1% 结晶紫室温染色 15 min，去离子水冲净后 37°C 烘干 30 min", LINE_KIND_TASK, [("wait", "step_duration"), ("wait", "step_duration")], "micro_biofilm"),
        ("- [ ] 37°C 摇床培养过夜活化单菌落", LINE_KIND_TASK, [("wait", "overnight_wait")], "micro_biofilm"),
        ("- [ ] 取过夜摇菌的菌液 1:100 稀释至新鲜 TSB，37°C 扩增 3 h 至对数期", LINE_KIND_TASK, [("ignore", "noise"), ("wait", "step_duration")], "micro_biofilm"),
        ("- [ ] 梯度稀释并涂布琼脂平板，手工操作约 25 min", LINE_KIND_TASK, [("hands_on", "step_duration")], "micro_biofilm"),
        ("- [ ] 琼脂平板 37°C 倒置培养 18 h 后计数 CFU", LINE_KIND_TASK, [("wait", "step_duration")], "micro_biofilm"),
        ("- [ ] 细菌甘油菌管 -80°C 冻存可稳定保存 1 年", LINE_KIND_TASK, [("ignore", "noise")], "micro_biofilm"),

        # --- Cell Biology & Flow Cytometry ---
        ("- [ ] 胰酶 37°C 消化 2 min（勿超 4 min），加入完全培养基终止后 1000 rpm 离心 5 min", LINE_KIND_TASK, [("wait", "step_duration"), ("ignore", "noise"), ("wait", "step_duration")], "cell"),
        ("- [ ] 96 孔板每孔加 10 μL CCK-8 试剂，操作 10 min，37°C 孵育 1.5 h", LINE_KIND_TASK, [("hands_on", "step_duration"), ("wait", "step_duration")], "cell"),
        ("- [ ] 取给药孵育 48 h 后的细胞上清测 LDH 释放", LINE_KIND_TASK, [("ignore", "noise")], "cell"),
        ("- [ ] Annexin V-FITC/PI 室温避光染色 15 min，1 h 内上流式检测", LINE_KIND_TASK, [("wait", "step_duration"), ("ignore", "noise")], "cell"),
        ("- [ ] 37°C 5% CO2 培养 48 h", LINE_KIND_TASK, [("wait", "step_duration")], "cell"),
        ("- [ ] 划痕并拍 0h 视野，耗时 20 min，继续培养 24 h 后复拍", LINE_KIND_TASK, [("hands_on", "step_duration"), ("wait", "step_duration")], "cell"),
        ("- [ ] 临用前 30 min 将 DMEM 放入 37°C 水浴预热", LINE_KIND_TASK, [("ignore", "noise")], "cell"),
        ("> 注意：DAPI 染色时间不超过 10 min，避免非特异性背景", LINE_KIND_QUOTE, [("ignore", "noise")], "cell"),

        # --- Western Blot / IF / ELISA / qPCR ---
        ("- [ ] 5% 脱脂奶室温摇床封闭 1 h，一抗 4°C 孵育过夜", LINE_KIND_TASK, [("wait", "step_duration"), ("wait", "overnight_wait")], "molecular"),
        ("- [ ] 次日 TBST 摇床洗膜 3 次，每次 10 min", LINE_KIND_TASK, [("cycle", "step_duration")], "molecular"),
        ("- [ ] 二抗室温孵育 1 h，随后 TBST 洗 3×5 min", LINE_KIND_TASK, [("wait", "step_duration"), ("cycle", "step_duration")], "molecular"),
        ("- [ ] 配制 qPCR 预混液并逐孔加样，操作 30 min", LINE_KIND_TASK, [("hands_on", "step_duration")], "molecular"),
        ("- [ ] 95°C 金属浴变性 10 min，冰上静置 5 min", LINE_KIND_TASK, [("wait", "step_duration"), ("wait", "step_duration")], "molecular"),
        ("- [ ] TMB 显色 12 min（不超过 20 min），加终止液后酶标仪读数 5 min", LINE_KIND_TASK, [("wait", "step_duration"), ("ignore", "noise"), ("hands_on", "step_duration")], "molecular"),
        ("- [ ] 剩余 RIPA 蛋白裂解液分装 -80°C 保存 6 个月", LINE_KIND_TASK, [("ignore", "noise")], "molecular"),
        ("- [ ] 荧光显微镜逐组拍照采图，预计 40 min", LINE_KIND_TASK, [("hands_on", "step_duration")], "molecular"),

        # --- Animal Experiment (Dosing / Wound / Harvest) ---
        ("- [ ] 小鼠逐只称重并尾静脉注射给药，操作 35 min，给药后 24 h 取材", LINE_KIND_TASK, [("hands_on", "step_duration"), ("ignore", "followup_offset")], "animal"),
        ("- [ ] 异氟烷吸入麻醉并建立背部 8 mm 全层创面，预计 1h30m", LINE_KIND_TASK, [("hands_on", "step_duration")], "animal"),
        ("- [ ] 术后 7 天拍摄创面愈合照片并测量面积", LINE_KIND_TASK, [("ignore", "followup_offset")], "animal"),
        ("- [ ] 感染后 48 h 摘眼球采血测 TNF-α", LINE_KIND_TASK, [("ignore", "followup_offset")], "animal"),
        ("- [ ] 创面皮肤组织 4% PFA 室温固定 24 h", LINE_KIND_TASK, [("wait", "step_duration")], "animal"),
        ("- [ ] 全血室温静置 30 min 后 4°C 3000 rpm 离心 15 min，血清 -80°C 保存 3 个月", LINE_KIND_TASK, [("wait", "step_duration"), ("wait", "step_duration"), ("ignore", "noise")], "animal"),
        ("- [ ] 造模后 14 天处死小鼠留取心肝脾肺肾", LINE_KIND_TASK, [("ignore", "followup_offset")], "animal"),
        ("- [ ] 灌胃针逐笼给药，共 30 只约耗时 25 min", LINE_KIND_TASK, [("hands_on", "step_duration")], "animal"),

        # --- English / Bilingual Mixed Protocols ---
        ("- [ ] Block membrane with 5% BSA at RT for 1 h", LINE_KIND_TASK, [("wait", "step_duration")], "molecular"),
        ("- [ ] Incubate primary antibody O/N at 4°C, then wash with PBST 3x5 min", LINE_KIND_TASK, [("wait", "overnight_wait"), ("cycle", "step_duration")], "molecular"),
        ("- [ ] Harvest cells cultured for 48 h and centrifuge at 300xg for 5 min", LINE_KIND_TASK, [("ignore", "noise"), ("wait", "step_duration")], "cell"),
        ("- [ ] Pipette serial dilutions across 96 wells for 15 min, then incubate at 37°C for 2 h", LINE_KIND_TASK, [("hands_on", "step_duration"), ("wait", "step_duration")], "cell"),
        ("- [ ] Store leftover stock at -20°C for up to 3 months", LINE_KIND_TASK, [("ignore", "noise")], "chem_prep"),
        ("- [ ] At 24 h post-treatment, collect serum for cytokine ELISA", LINE_KIND_TASK, [("ignore", "followup_offset")], "animal"),
        ("- [ ] Irradiate hydrogel discs under 405 nm light for 45 s", LINE_KIND_TASK, [("hands_on", "step_duration")], "biomaterials_hydrogel"),
        ("- [ ] Incubate cells with drug for 15-20 min at 37°C (note: do not exceed 30 min)", LINE_KIND_TASK, [("wait", "step_duration"), ("ignore", "noise")], "cell"),
        ("- [ ] Stain slices with H&E, rinse 3 cycles of 5 min", LINE_KIND_TASK, [("cycle", "step_duration")], "animal"),
        ("- [ ] Prepare fresh PBS buffer 1 h before use", LINE_KIND_TASK, [("ignore", "noise")], "chem_prep"),
        ("- [ ] 半小时水浴溶解后过滤除菌，操作 10 min", LINE_KIND_TASK, [("wait", "step_duration"), ("hands_on", "step_duration")], "biomaterials_hydrogel"),
        ("- [ ] 室温避光显色一刻钟，立即上机读数", LINE_KIND_TASK, [("wait", "step_duration")], "molecular"),
        ("- [ ] 室温超声消泡 10 min，4°C 过夜静置脱泡", LINE_KIND_TASK, [("wait", "step_duration"), ("wait", "overnight_wait")], "biomaterials_hydrogel"),
        ("- [ ] 取孵育 2 h 后的细胞弃上清，补加新鲜培养基", LINE_KIND_TASK, [("ignore", "noise")], "cell"),
        ("- [ ] 给药后 6 h 进行活体荧光成像扫描", LINE_KIND_TASK, [("ignore", "followup_offset")], "animal"),
        ("- [ ] 121°C 高压灭菌 20 min，自然冷却至室温", LINE_KIND_TASK, [("wait", "step_duration")], "micro_biofilm"),
    ]

    blind: List[MentionSample] = []
    for idx, (line, lk, labels, dom) in enumerate(raw_cases):
        if not labels:
            # Verify harvester extracts 0 mentions on pure title without duration
            ms = harvest_mentions(line)
            if ms:
                raise ValueError(f"Expected 0 mentions on {line!r}, got {[m.raw for m in ms]}")
            continue
        _add_labeled_line(blind, line, lk, labels, f"blind_{idx:03d}", dom, split="blind")
    return blind
