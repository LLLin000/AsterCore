"""Train, ablate, quantize, calibrate, and export `step-time-kb-v1.0.0` (pure-Go INT8 Tiny-MLP).

Runs a 3-way ablation on strict zero-leakage Group-Split Held-Out Test + Hand-Authored Blind Suite:
  1. Pure deterministic wet-lab keyword baseline
  2. Pure linear hashed KB model (no hidden layer)
  3. Ours: Directional Anchor-Window Tiny-MLP (H=32, residual dense skip, INT8 quantized,
     asymmetric false-positive penalty, Temperature Scaling calibration)

Usage:
  python3 AsterCore/asterdoc/steptime_train/train.py
"""
from __future__ import annotations

import base64
import json
import math
import pathlib
import struct
import sys
import time
from typing import Dict, List, Sequence, Tuple

import numpy as np

SCRIPT_DIR = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(SCRIPT_DIR))

from dataset import (
    ANCHOR_TO_ID,
    ROLE_TO_ID,
    MentionSample,
    build_grouped_corpus,
    build_unseen_blind_suite,
)
from features import (
    ANCHOR_LABELS,
    DENSE_DIM,
    HASH_BUCKETS,
    HIDDEN_DIM,
    ROLE_LABELS,
    extract_mention_features,
    harvest_mentions,
)

MODEL_VERSION = "step-time-kb-v1.0.0"
SEED = 20261228
OUT_GO = SCRIPT_DIR.parent / "steptime_model_weights.go"
OUT_REPORT = SCRIPT_DIR / "eval_report.json"
OUT_PARITY = SCRIPT_DIR / "golden_parity.json"


# ---------------------------------------------------------------------------
# Data preparation
# ---------------------------------------------------------------------------

def featurize_samples(samples: Sequence[MentionSample]):
    sparse_list: List[List[Tuple[int, float]]] = []
    dense_mat = np.zeros((len(samples), DENSE_DIM), dtype=np.float32)
    y_role = np.zeros(len(samples), dtype=np.int64)
    y_anchor = np.zeros(len(samples), dtype=np.int64)

    for i, s in enumerate(samples):
        ms = harvest_mentions(s.line)
        m = ms[s.mention_idx]
        sp, dn = extract_mention_features(s.line, m, s.line_kind, len(ms))
        sparse_list.append(sp)
        dense_mat[i] = np.asarray(dn, dtype=np.float32)
        y_role[i] = s.role
        y_anchor[i] = s.anchor
    return sparse_list, dense_mat, y_role, y_anchor


def sparse_to_dense_matrix(sparse_list: Sequence[Sequence[Tuple[int, float]]]) -> np.ndarray:
    mat = np.zeros((len(sparse_list), HASH_BUCKETS), dtype=np.float32)
    for i, pairs in enumerate(sparse_list):
        for b, v in pairs:
            mat[i, b] = v
    return mat


# ---------------------------------------------------------------------------
# Metrics & Evaluation
# ---------------------------------------------------------------------------

def softmax(logits: np.ndarray) -> np.ndarray:
    z = logits - np.max(logits, axis=1, keepdims=True)
    e = np.exp(z)
    return e / np.sum(e, axis=1, keepdims=True)


def compute_metrics(y_true: np.ndarray, y_pred: np.ndarray, num_classes: int, labels: Sequence[str]) -> Dict:
    acc = float(np.mean(y_true == y_pred)) if len(y_true) > 0 else 0.0
    per_class = {}
    f1s = []
    for c in range(num_classes):
        tp = int(np.sum((y_true == c) & (y_pred == c)))
        fp = int(np.sum((y_true != c) & (y_pred == c)))
        fn = int(np.sum((y_true == c) & (y_pred != c)))
        supp = int(np.sum(y_true == c))
        prec = tp / (tp + fp) if (tp + fp) > 0 else 0.0
        rec = tp / (tp + fn) if (tp + fn) > 0 else 0.0
        f1 = (2 * prec * rec / (prec + rec)) if (prec + rec) > 0 else 0.0
        per_class[labels[c]] = {
            "precision": round(prec, 4),
            "recall": round(rec, 4),
            "f1": round(f1, 4),
            "support": supp,
        }
        if supp > 0:
            f1s.append(f1)
    macro_f1 = float(np.mean(f1s)) if f1s else 0.0
    return {
        "count": int(len(y_true)),
        "accuracy": round(acc, 4),
        "macro_f1": round(macro_f1, 4),
        "per_class": per_class,
    }


def ignore_false_positive_rate(y_true_role: np.ndarray, y_pred_role: np.ndarray) -> float:
    """Fraction of true `ignore` mentions erroneously promoted to active step durations."""
    ign = ROLE_TO_ID["ignore"]
    mask = y_true_role == ign
    total_ign = int(np.sum(mask))
    if total_ign == 0:
        return 0.0
    fp = int(np.sum(mask & (y_pred_role != ign)))
    return fp / total_ign


def expected_calibration_error(probs: np.ndarray, y_true: np.ndarray, bins: int = 10) -> float:
    conf = np.max(probs, axis=1)
    preds = np.argmax(probs, axis=1)
    acc = (preds == y_true).astype(np.float64)
    ece = 0.0
    n = len(y_true)
    if n == 0:
        return 0.0
    for b in range(bins):
        lo = b / bins
        hi = (b + 1) / bins
        mask = (conf > lo) & (conf <= hi) if b > 0 else (conf >= lo) & (conf <= hi)
        cnt = int(np.sum(mask))
        if cnt > 0:
            ece += (cnt / n) * abs(float(np.mean(acc[mask])) - float(np.mean(conf[mask])))
    return round(float(ece), 4)


# ---------------------------------------------------------------------------
# Ablation 1: Pure Deterministic Keyword Baseline
# ---------------------------------------------------------------------------

def predict_rule_baseline(dense_mat: np.ndarray) -> Tuple[np.ndarray, np.ndarray]:
    n = dense_mat.shape[0]
    p_role = np.zeros(n, dtype=np.int64)
    p_anchor = np.zeros(n, dtype=np.int64)
    for i in range(n):
        d = dense_mat[i]
        is_overnight = d[7] > 0.5
        is_cycle = d[8] > 0.5
        is_quote = d[14] > 0.5
        in_parens = d[15] > 0.5
        after_note = d[16] > 0.5
        limit_cmp = d[21] > 0.5
        before_prep = d[22] > 0.5
        after_followup = d[23] > 0.5
        right_de = d[24] > 0.5
        right_valid = d[26] > 0.5
        storage_verb = d[27] > 0.5
        wait_verb = d[28] > 0.5
        handson_verb = d[29] > 0.5

        if after_followup:
            p_role[i] = ROLE_TO_ID["ignore"]
            p_anchor[i] = ANCHOR_TO_ID["followup_offset"]
        elif is_quote or after_note or storage_verb or right_valid or before_prep or right_de or (in_parens and limit_cmp):
            p_role[i] = ROLE_TO_ID["ignore"]
            p_anchor[i] = ANCHOR_TO_ID["noise"]
        elif is_cycle:
            p_role[i] = ROLE_TO_ID["cycle"]
            p_anchor[i] = ANCHOR_TO_ID["step_duration"]
        elif is_overnight:
            p_role[i] = ROLE_TO_ID["wait"]
            p_anchor[i] = ANCHOR_TO_ID["overnight_wait"]
        elif handson_verb and not wait_verb:
            p_role[i] = ROLE_TO_ID["hands_on"]
            p_anchor[i] = ANCHOR_TO_ID["step_duration"]
        else:
            p_role[i] = ROLE_TO_ID["wait"]
            p_anchor[i] = ANCHOR_TO_ID["step_duration"]
    return p_role, p_anchor


# ---------------------------------------------------------------------------
# Ablation 2: Pure Linear Multi-Task KB Model
# ---------------------------------------------------------------------------

def train_linear_kb(
    X_tr: np.ndarray, y_r_tr: np.ndarray, y_a_tr: np.ndarray,
    epochs: int = 120, lr: float = 0.08, wd: float = 2e-4,
):
    rng = np.random.default_rng(SEED)
    in_dim = X_tr.shape[1]
    Wr = np.zeros((4, in_dim), dtype=np.float32)
    br = np.zeros(4, dtype=np.float32)
    Wa = np.zeros((4, in_dim), dtype=np.float32)
    ba = np.zeros(4, dtype=np.float32)

    m_wr, v_wr = np.zeros_like(Wr), np.zeros_like(Wr)
    m_br, v_br = np.zeros_like(br), np.zeros_like(br)
    m_wa, v_wa = np.zeros_like(Wa), np.zeros_like(Wa)
    m_ba, v_ba = np.zeros_like(ba), np.zeros_like(ba)

    # Asymmetric sample weights (penalize ignore/noise FP heavily)
    role_cw = np.array([1.15, 1.0, 1.15, 1.85], dtype=np.float32)
    anc_cw = np.array([1.0, 1.3, 1.5, 1.75], dtype=np.float32)

    n = X_tr.shape[0]
    bs = 128
    step = 0
    for ep in range(epochs):
        perm = rng.permutation(n)
        cur_lr = lr * 0.5 * (1.0 + math.cos(math.pi * ep / epochs))
        for start in range(0, n, bs):
            idx = perm[start : start + bs]
            xb = X_tr[idx]
            yr = y_r_tr[idx]
            ya = y_a_tr[idx]
            b = len(idx)

            lr_log = xb @ Wr.T + br
            la_log = xb @ Wa.T + ba
            pr = softmax(lr_log)
            pa = softmax(la_log)

            sw_r = role_cw[yr]
            sw_a = anc_cw[ya]
            dr = pr.copy()
            dr[np.arange(b), yr] -= 1.0
            dr = (dr * sw_r[:, None]) / np.sum(sw_r)

            da = pa.copy()
            da[np.arange(b), ya] -= 1.0
            da = (da * sw_a[:, None]) / np.sum(sw_a)

            g_wr = dr.T @ xb + wd * Wr
            g_br = np.sum(dr, axis=0)
            g_wa = da.T @ xb + wd * Wa
            g_ba = np.sum(da, axis=0)

            step += 1
            for P, G, M, V in (
                (Wr, g_wr, m_wr, v_wr), (br, g_br, m_br, v_br),
                (Wa, g_wa, m_wa, v_wa), (ba, g_ba, m_ba, v_ba),
            ):
                M[:] = 0.9 * M + 0.1 * G
                V[:] = 0.999 * V + 0.001 * (G * G)
                mh = M / (1.0 - 0.9 ** step)
                vh = V / (1.0 - 0.999 ** step)
                P -= cur_lr * mh / (np.sqrt(vh) + 1e-8)

    return Wr, br, Wa, ba


# ---------------------------------------------------------------------------
# Ablation 3 (OURS): Directional Anchor-Window Tiny-MLP with Residual Dense Skip
# ---------------------------------------------------------------------------

class StepTimeTinyMLP:
    """
    h = ReLU(X_sparse @ W1_s.T + X_dense @ W1_d.T + b1)      [H=32]
    z = concat(h, X_dense)                                   [64]
    logits_role   = z @ W_role.T + b_role                    [4]
    logits_anchor = z @ W_anchor.T + b_anchor                [4]
    """
    def __init__(self, seed: int = SEED):
        rng = np.random.default_rng(seed)
        self.W1_s = (rng.standard_normal((HIDDEN_DIM, HASH_BUCKETS)).astype(np.float32) * math.sqrt(2.0 / HASH_BUCKETS))
        self.W1_d = (rng.standard_normal((HIDDEN_DIM, DENSE_DIM)).astype(np.float32) * math.sqrt(2.0 / DENSE_DIM))
        self.b1 = np.zeros(HIDDEN_DIM, dtype=np.float32)
        z_dim = HIDDEN_DIM + DENSE_DIM
        self.W_role = (rng.standard_normal((4, z_dim)).astype(np.float32) * math.sqrt(1.0 / z_dim))
        self.b_role = np.zeros(4, dtype=np.float32)
        self.W_anc = (rng.standard_normal((4, z_dim)).astype(np.float32) * math.sqrt(1.0 / z_dim))
        self.b_anc = np.zeros(4, dtype=np.float32)
        self.T_role = 1.0
        self.T_anc = 1.0
        self.abstain_thresh = 0.50

    def forward(self, Xs: np.ndarray, Xd: np.ndarray, train_dropout: float = 0.0, rng=None):
        if train_dropout > 0.0 and rng is not None:
            mask_s = (rng.random(Xs.shape, dtype=np.float32) >= train_dropout).astype(np.float32) / (1.0 - train_dropout)
            xs_in = Xs * mask_s
        else:
            xs_in = Xs
        pre = xs_in @ self.W1_s.T + Xd @ self.W1_d.T + self.b1
        h = np.maximum(pre, 0.0)
        if train_dropout > 0.0 and rng is not None:
            h_mask = (rng.random(h.shape, dtype=np.float32) >= 0.12).astype(np.float32) / 0.88
            h_drop = h * h_mask
        else:
            h_mask = None
            h_drop = h
        z = np.concatenate([h_drop, Xd], axis=1)
        lr_log = z @ self.W_role.T + self.b_role
        la_log = z @ self.W_anc.T + self.b_anc
        return lr_log, la_log, (xs_in, pre, h_drop, h_mask, z)

    def fit(
        self,
        Xs_tr: np.ndarray, Xd_tr: np.ndarray, yr_tr: np.ndarray, ya_tr: np.ndarray,
        Xs_val: np.ndarray, Xd_val: np.ndarray, yr_val: np.ndarray, ya_val: np.ndarray,
        epochs: int = 150, lr: float = 0.012, wd: float = 6e-4,
    ):
        rng = np.random.default_rng(SEED + 1)
        params = [self.W1_s, self.W1_d, self.b1, self.W_role, self.b_role, self.W_anc, self.b_anc]
        ms = [np.zeros_like(p) for p in params]
        vs = [np.zeros_like(p) for p in params]

        role_cw = np.array([1.25, 1.0, 1.20, 2.20], dtype=np.float32)
        anc_cw = np.array([1.0, 1.40, 1.60, 2.00], dtype=np.float32)

        n = Xs_tr.shape[0]
        bs = 96
        step = 0
        best_val_score = -1.0
        best_snapshot = None

        for ep in range(epochs):
            perm = rng.permutation(n)
            cur_lr = lr * (0.08 + 0.92 * 0.5 * (1.0 + math.cos(math.pi * ep / epochs)))
            for start in range(0, n, bs):
                idx = perm[start : start + bs]
                xs_b = Xs_tr[idx]
                xd_b = Xd_tr[idx]
                yr = yr_tr[idx]
                ya = ya_tr[idx]
                b = len(idx)

                lr_log, la_log, (xs_in, pre, _h_drop, h_mask, z) = self.forward(xs_b, xd_b, train_dropout=0.18, rng=rng)
                pr = softmax(lr_log)
                pa = softmax(la_log)

                # Label smoothing 0.03 for calibrated probabilities
                eps = 0.03
                yr_oh = np.full((b, 4), eps / 4.0, dtype=np.float32)
                yr_oh[np.arange(b), yr] += (1.0 - eps)
                ya_oh = np.full((b, 4), eps / 4.0, dtype=np.float32)
                ya_oh[np.arange(b), ya] += (1.0 - eps)

                sw_r = role_cw[yr]
                sw_a = anc_cw[ya]
                dr = ((pr - yr_oh) * sw_r[:, None]) / np.sum(sw_r)
                da = ((pa - ya_oh) * sw_a[:, None]) / np.sum(sw_a)

                # Asymmetric extra push: if true is ignore/noise and predicted active prob is high
                ign_id = ROLE_TO_ID["ignore"]
                fp_mask_r = (yr == ign_id).astype(np.float32)[:, None]
                dr = dr + 0.15 * fp_mask_r * (pr - yr_oh) / max(1.0, float(np.sum(fp_mask_r)))

                g_W_role = dr.T @ z + wd * self.W_role
                g_b_role = np.sum(dr, axis=0)
                g_W_anc = da.T @ z + wd * self.W_anc
                g_b_anc = np.sum(da, axis=0)

                dz = dr @ self.W_role + 0.85 * (da @ self.W_anc)
                dh = dz[:, :HIDDEN_DIM]
                if h_mask is not None:
                    dh = dh * h_mask
                dpre = dh * (pre > 0.0).astype(np.float32)

                g_W1_s = dpre.T @ xs_in + wd * self.W1_s
                g_W1_d = dpre.T @ xd_b + wd * self.W1_d
                g_b1 = np.sum(dpre, axis=0)

                grads = [g_W1_s, g_W1_d, g_b1, g_W_role, g_b_role, g_W_anc, g_b_anc]
                step += 1
                for P, G, M, V in zip(params, grads, ms, vs):
                    M[:] = 0.9 * M + 0.1 * G
                    V[:] = 0.999 * V + 0.001 * (G * G)
                    mh = M / (1.0 - 0.9 ** step)
                    vh = V / (1.0 - 0.999 ** step)
                    P -= cur_lr * mh / (np.sqrt(vh) + 1e-8)

            if (ep + 1) % 5 == 0 or ep == epochs - 1:
                vr_log, va_log, _ = self.forward(Xs_val, Xd_val)
                vr_pred = np.argmax(vr_log, axis=1)
                va_pred = np.argmax(va_log, axis=1)
                f1_r = compute_metrics(yr_val, vr_pred, 4, ROLE_LABELS)["macro_f1"]
                f1_a = compute_metrics(ya_val, va_pred, 4, ANCHOR_LABELS)["macro_f1"]
                ign_fp = ignore_false_positive_rate(yr_val, vr_pred)
                score = 0.55 * f1_r + 0.45 * f1_a - 0.6 * ign_fp
                if score > best_val_score:
                    best_val_score = score
                    best_snapshot = [p.copy() for p in params]

        if best_snapshot is not None:
            for P, S in zip(params, best_snapshot):
                P[:] = S

    def quantize_int8(self) -> Dict:
        """Per-row symmetric INT8 quantization matching Go runtime bit-for-bit."""
        def q_row(mat: np.ndarray) -> Tuple[np.ndarray, np.ndarray]:
            max_abs = np.max(np.abs(mat), axis=1)
            scales = np.where(max_abs > 1e-8, max_abs / 127.0, 1.0 / 127.0).astype(np.float32)
            q = np.clip(np.round(mat / scales[:, None]), -127, 127).astype(np.int8)
            return q, scales

        q_w1s, s_w1s = q_row(self.W1_s)
        q_w1d, s_w1d = q_row(self.W1_d)
        q_wr, s_wr = q_row(self.W_role)
        q_wa, s_wa = q_row(self.W_anc)
        return {
            "q_w1s": q_w1s, "s_w1s": s_w1s,
            "q_w1d": q_w1d, "s_w1d": s_w1d,
            "b1": self.b1.astype(np.float32),
            "q_wr": q_wr, "s_wr": s_wr,
            "b_role": self.b_role.astype(np.float32),
            "q_wa": q_wa, "s_wa": s_wa,
            "b_anc": self.b_anc.astype(np.float32),
            "T_role": float(self.T_role),
            "T_anc": float(self.T_anc),
            "abstain_thresh": float(self.abstain_thresh),
        }


def forward_quantized(q: Dict, Xs: np.ndarray, Xd: np.ndarray) -> Tuple[np.ndarray, np.ndarray]:
    """Exact dequantize-and-forward matching pure-Go `steptime_kb.go`."""
    w1s = q["q_w1s"].astype(np.float32) * q["s_w1s"][:, None]
    w1d = q["q_w1d"].astype(np.float32) * q["s_w1d"][:, None]
    wr = q["q_wr"].astype(np.float32) * q["s_wr"][:, None]
    wa = q["q_wa"].astype(np.float32) * q["s_wa"][:, None]

    pre = Xs @ w1s.T + Xd @ w1d.T + q["b1"]
    h = np.maximum(pre, 0.0)
    z = np.concatenate([h, Xd], axis=1)
    lr_log = z @ wr.T + q["b_role"]
    la_log = z @ wa.T + q["b_anc"]
    return lr_log, la_log


def fit_temperature(logits: np.ndarray, y_true: np.ndarray) -> float:
    best_t = 1.0
    best_nll = float("inf")
    for t_i in range(40, 260, 5):
        t = t_i / 100.0
        p = softmax(logits / t)
        nll = -float(np.mean(np.log(np.clip(p[np.arange(len(y_true)), y_true], 1e-9, 1.0))))
        if nll < best_nll:
            best_nll = nll
            best_t = t
    return best_t


def apply_calibrated_gate(
    lr_log: np.ndarray, la_log: np.ndarray, T_role: float, T_anc: float, thresh: float
) -> Tuple[np.ndarray, np.ndarray, np.ndarray, np.ndarray]:
    pr = softmax(lr_log / T_role)
    pa = softmax(la_log / T_anc)
    pred_r = np.argmax(pr, axis=1)
    pred_a = np.argmax(pa, axis=1)
    conf_r = np.max(pr, axis=1)
    ign = ROLE_TO_ID["ignore"]
    noise = ANCHOR_TO_ID["noise"]
    # Conservative gate: if active prediction is below threshold, abstain to ignore/noise
    low_conf = (pred_r != ign) & (conf_r < thresh)
    pred_r = np.where(low_conf, ign, pred_r)
    pred_a = np.where(low_conf, noise, pred_a)
    return pred_r, pred_a, pr, pa


# ---------------------------------------------------------------------------
# Pure-Go Weight Exporter
# ---------------------------------------------------------------------------

def _fmt_f32_slice(arr: np.ndarray) -> str:
    return ", ".join(f"{float(v):.8g}" for v in arr.tolist())


def _b64_int8(arr: np.ndarray) -> str:
    raw = np.ascontiguousarray(arr, dtype=np.int8).tobytes()
    return base64.b64encode(raw).decode("ascii")


def _wrap_b64(s: str, width: int = 96) -> str:
    lines = [s[i : i + width] for i in range(0, len(s), width)]
    return " +\n\t\t".join(f'"{ln}"' for ln in lines)


def export_go_weights(
    q: Dict,
    weight_bytes: int,
    train_count: int,
    test_count: int,
    blind_count: int,
    test_macro_f1: float,
    blind_macro_f1: float,
    blind_ign_fp: float,
) -> None:
    content = f"""// Code generated by asterdoc/steptime_train/train.py. DO NOT EDIT.

package asterdoc

import "encoding/base64"

// StepTimeModelMeta describes the compiled-in pure-Go INT8 step timing model.
type StepTimeModelMeta struct {{
	ModelVersion      string  `json:"modelVersion"`
	TrainedMentions   int     `json:"trainedMentions"`
	HeldOutMentions   int     `json:"heldOutMentions"`
	BlindMentions     int     `json:"blindMentions"`
	HeldOutMacroF1    float64 `json:"heldOutMacroF1"`
	BlindMacroF1      float64 `json:"blindMacroF1"`
	BlindIgnoreFPRate float64 `json:"blindIgnoreFpRate"`
	WeightBytes       int     `json:"weightBytes"`
	QuantizationBits  int     `json:"quantizationBits"`
	HashBuckets       int     `json:"hashBuckets"`
	DenseDim          int     `json:"denseDim"`
	HiddenDim         int     `json:"hiddenDim"`
}}

const (
	stepTimeModelVersion      = "{MODEL_VERSION}"
	stepTimeTrainedMentions   = {train_count}
	stepTimeHeldOutMentions   = {test_count}
	stepTimeBlindMentions     = {blind_count}
	stepTimeHeldOutMacroF1    = {test_macro_f1:.4f}
	stepTimeBlindMacroF1      = {blind_macro_f1:.4f}
	stepTimeBlindIgnoreFPRate = {blind_ign_fp:.4f}
	stepTimeWeightBytes       = {weight_bytes}
	stepTimeQuantizationBits  = 8

	stepTimeHashBuckets = {HASH_BUCKETS}
	stepTimeDenseDim    = {DENSE_DIM}
	stepTimeHiddenDim   = {HIDDEN_DIM}
	stepTimeZDim        = {HIDDEN_DIM + DENSE_DIM}
	stepTimeNumRoles    = 4
	stepTimeNumAnchors  = 4

	stepTimeTempRole       float32 = {q["T_role"]:.6g}
	stepTimeTempAnchor     float32 = {q["T_anc"]:.6g}
	stepTimeAbstainThresh  float32 = {q["abstain_thresh"]:.6g}
)

var (
	stepTimeRoleLabels   = [4]string{{"hands_on", "wait", "cycle", "ignore"}}
	stepTimeAnchorLabels = [4]string{{"step_duration", "overnight_wait", "followup_offset", "noise"}}

	stepTimeW1SScales = [{HIDDEN_DIM}]float32{{{_fmt_f32_slice(q["s_w1s"])}}}
	stepTimeW1DScales = [{HIDDEN_DIM}]float32{{{_fmt_f32_slice(q["s_w1d"])}}}
	stepTimeB1        = [{HIDDEN_DIM}]float32{{{_fmt_f32_slice(q["b1"])}}}

	stepTimeWRoleScales = [4]float32{{{_fmt_f32_slice(q["s_wr"])}}}
	stepTimeBRole       = [4]float32{{{_fmt_f32_slice(q["b_role"])}}}

	stepTimeWAncScales = [4]float32{{{_fmt_f32_slice(q["s_wa"])}}}
	stepTimeBAnc       = [4]float32{{{_fmt_f32_slice(q["b_anc"])}}}

	stepTimeW1SB64 = {_wrap_b64(_b64_int8(q["q_w1s"]))}

	stepTimeW1DB64 = {_wrap_b64(_b64_int8(q["q_w1d"]))}

	stepTimeWRoleB64 = {_wrap_b64(_b64_int8(q["q_wr"]))}

	stepTimeWAncB64 = {_wrap_b64(_b64_int8(q["q_wa"]))}
)

type decodedStepTimeWeights struct {{
	w1s   []int8 // [HiddenDim * HashBuckets]
	w1d   []int8 // [HiddenDim * DenseDim]
	wRole []int8 // [4 * ZDim]
	wAnc  []int8 // [4 * ZDim]
}}

func decodeInt8B64(b64 string, want int) []int8 {{
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(raw) != want {{
		return make([]int8, want)
	}}
	out := make([]int8, want)
	for i, b := range raw {{
		out[i] = int8(b)
	}}
	return out
}}

var stepTimeWeights = decodedStepTimeWeights{{
	w1s:   decodeInt8B64(stepTimeW1SB64, stepTimeHiddenDim*stepTimeHashBuckets),
	w1d:   decodeInt8B64(stepTimeW1DB64, stepTimeHiddenDim*stepTimeDenseDim),
	wRole: decodeInt8B64(stepTimeWRoleB64, stepTimeNumRoles*stepTimeZDim),
	wAnc:  decodeInt8B64(stepTimeWAncB64, stepTimeNumAnchors*stepTimeZDim),
}}

// StepTimeKBMetadata returns compiled-in model metadata for diagnostics and tests.
func StepTimeKBMetadata() StepTimeModelMeta {{
	return StepTimeModelMeta{{
		ModelVersion:      stepTimeModelVersion,
		TrainedMentions:   stepTimeTrainedMentions,
		HeldOutMentions:   stepTimeHeldOutMentions,
		BlindMentions:     stepTimeBlindMentions,
		HeldOutMacroF1:    stepTimeHeldOutMacroF1,
		BlindMacroF1:      stepTimeBlindMacroF1,
		BlindIgnoreFPRate: stepTimeBlindIgnoreFPRate,
		WeightBytes:       stepTimeWeightBytes,
		QuantizationBits:  stepTimeQuantizationBits,
		HashBuckets:       stepTimeHashBuckets,
		DenseDim:          stepTimeDenseDim,
		HiddenDim:         stepTimeHiddenDim,
	}}
}}
"""
    OUT_GO.write_text(content, encoding="utf-8")


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------

def main() -> None:
    t0 = time.time()
    corpus = build_grouped_corpus(SEED)
    blind = build_unseen_blind_suite()

    tr_s = [s for s in corpus if s.split == "train"]
    va_s = [s for s in corpus if s.split == "val"]
    te_s = [s for s in corpus if s.split == "test"]

    sp_tr, xd_tr, yr_tr, ya_tr = featurize_samples(tr_s)
    sp_va, xd_va, yr_va, ya_va = featurize_samples(va_s)
    sp_te, xd_te, yr_te, ya_te = featurize_samples(te_s)
    sp_bl, xd_bl, yr_bl, ya_bl = featurize_samples(blind)

    xs_tr = sparse_to_dense_matrix(sp_tr)
    xs_va = sparse_to_dense_matrix(sp_va)
    xs_te = sparse_to_dense_matrix(sp_te)
    xs_bl = sparse_to_dense_matrix(sp_bl)

    print(f"Dataset splits -> train={len(tr_s)} val={len(va_s)} held_out_test={len(te_s)} unseen_blind={len(blind)}")

    # 1) Ablation 1: Rule Baseline
    r_te_r, r_te_a = predict_rule_baseline(xd_te)
    r_bl_r, r_bl_a = predict_rule_baseline(xd_bl)
    ablation_rules = {
        "held_out_role": compute_metrics(yr_te, r_te_r, 4, ROLE_LABELS),
        "held_out_anchor": compute_metrics(ya_te, r_te_a, 4, ANCHOR_LABELS),
        "held_out_ignore_fp": round(ignore_false_positive_rate(yr_te, r_te_r), 4),
        "blind_role": compute_metrics(yr_bl, r_bl_r, 4, ROLE_LABELS),
        "blind_anchor": compute_metrics(ya_bl, r_bl_a, 4, ANCHOR_LABELS),
        "blind_ignore_fp": round(ignore_false_positive_rate(yr_bl, r_bl_r), 4),
    }

    # 2) Ablation 2: Linear KB
    X_tr_lin = np.concatenate([xs_tr, xd_tr], axis=1)
    X_te_lin = np.concatenate([xs_te, xd_te], axis=1)
    X_bl_lin = np.concatenate([xs_bl, xd_bl], axis=1)
    Wr, br, Wa, ba = train_linear_kb(X_tr_lin, yr_tr, ya_tr)
    lin_te_r = np.argmax(X_te_lin @ Wr.T + br, axis=1)
    lin_te_a = np.argmax(X_te_lin @ Wa.T + ba, axis=1)
    lin_bl_r = np.argmax(X_bl_lin @ Wr.T + br, axis=1)
    lin_bl_a = np.argmax(X_bl_lin @ Wa.T + ba, axis=1)
    ablation_linear = {
        "held_out_role": compute_metrics(yr_te, lin_te_r, 4, ROLE_LABELS),
        "held_out_anchor": compute_metrics(ya_te, lin_te_a, 4, ANCHOR_LABELS),
        "held_out_ignore_fp": round(ignore_false_positive_rate(yr_te, lin_te_r), 4),
        "blind_role": compute_metrics(yr_bl, lin_bl_r, 4, ROLE_LABELS),
        "blind_anchor": compute_metrics(ya_bl, lin_bl_a, 4, ANCHOR_LABELS),
        "blind_ignore_fp": round(ignore_false_positive_rate(yr_bl, lin_bl_r), 4),
    }

    # 3) Ablation 3 (OURS): Directional Anchor-Window Tiny-MLP (H=32) + INT8 + Temp Scaling
    mlp = StepTimeTinyMLP(SEED)
    mlp.fit(xs_tr, xd_tr, yr_tr, ya_tr, xs_va, xd_va, yr_va, ya_va)
    q = mlp.quantize_int8()

    # Temperature calibration on validation set using QUANTIZED logits
    va_lr, va_la = forward_quantized(q, xs_va, xd_va)
    q["T_role"] = fit_temperature(va_lr, yr_va)
    q["T_anc"] = fit_temperature(va_la, ya_va)
    q["abstain_thresh"] = 0.52

    te_lr, te_la = forward_quantized(q, xs_te, xd_te)
    bl_lr, bl_la = forward_quantized(q, xs_bl, xd_bl)

    te_pr, te_pa, te_prob_r, te_prob_a = apply_calibrated_gate(te_lr, te_la, q["T_role"], q["T_anc"], q["abstain_thresh"])
    bl_pr, bl_pa, bl_prob_r, bl_prob_a = apply_calibrated_gate(bl_lr, bl_la, q["T_role"], q["T_anc"], q["abstain_thresh"])

    te_role_m = compute_metrics(yr_te, te_pr, 4, ROLE_LABELS)
    te_anc_m = compute_metrics(ya_te, te_pa, 4, ANCHOR_LABELS)
    te_ign_fp = ignore_false_positive_rate(yr_te, te_pr)

    bl_role_m = compute_metrics(yr_bl, bl_pr, 4, ROLE_LABELS)
    bl_anc_m = compute_metrics(ya_bl, bl_pa, 4, ANCHOR_LABELS)
    bl_ign_fp = ignore_false_positive_rate(yr_bl, bl_pr)

    weight_bytes = (
        q["q_w1s"].size + q["q_w1d"].size + q["q_wr"].size + q["q_wa"].size
        + 4 * (q["s_w1s"].size + q["s_w1d"].size + q["b1"].size + q["s_wr"].size + q["b_role"].size + q["s_wa"].size + q["b_anc"].size)
    )

    # Collect any errors on unseen blind set for honest inspection
    blind_errors = []
    for i, s in enumerate(blind):
        if bl_pr[i] != yr_bl[i] or bl_pa[i] != ya_bl[i]:
            blind_errors.append({
                "line": s.line,
                "mention": s.mention_raw,
                "true_role": ROLE_LABELS[yr_bl[i]],
                "pred_role": ROLE_LABELS[bl_pr[i]],
                "true_anchor": ANCHOR_LABELS[ya_bl[i]],
                "pred_anchor": ANCHOR_LABELS[bl_pa[i]],
                "conf_role": round(float(np.max(bl_prob_r[i])), 4),
            })

    report = {
        "model_version": MODEL_VERSION,
        "seed": SEED,
        "train_seconds": round(time.time() - t0, 2),
        "architecture": f"directional_anchor_tiny_mlp_h{HIDDEN_DIM}_residual_dense_skip_int8",
        "weight_bytes": int(weight_bytes),
        "weight_kb": round(weight_bytes / 1024.0, 2),
        "calibration": {
            "T_role": q["T_role"],
            "T_anchor": q["T_anc"],
            "abstain_thresh": q["abstain_thresh"],
            "held_out_role_ece": expected_calibration_error(te_prob_r, yr_te),
            "blind_role_ece": expected_calibration_error(bl_prob_r, yr_bl),
        },
        "splits": {
            "train_mentions": len(tr_s),
            "val_mentions": len(va_s),
            "held_out_test_mentions": len(te_s),
            "unseen_blind_mentions": len(blind),
        },
        "ablation": {
            "1_rule_baseline": ablation_rules,
            "2_linear_kb": ablation_linear,
            "3_ours_tiny_mlp_int8": {
                "held_out_role": te_role_m,
                "held_out_anchor": te_anc_m,
                "held_out_ignore_fp": round(te_ign_fp, 4),
                "blind_role": bl_role_m,
                "blind_anchor": bl_anc_m,
                "blind_ignore_fp": round(bl_ign_fp, 4),
                "blind_errors": blind_errors,
            },
        },
    }

    OUT_REPORT.write_text(json.dumps(report, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    # Export golden parity cases for Go unit test bit-exact verification
    parity_indices = [0, 1, 2, 4, 7, 9, 14, 21, 24, 30, 39, 44, 52, 57, 63]
    parity_cases = []
    for idx in parity_indices:
        if idx >= len(blind):
            continue
        s = blind[idx]
        ms = harvest_mentions(s.line)
        m = ms[s.mention_idx]
        sp, dn = extract_mention_features(s.line, m, s.line_kind, len(ms))
        xs1 = sparse_to_dense_matrix([sp])
        xd1 = np.asarray([dn], dtype=np.float32)
        lr1, la1 = forward_quantized(q, xs1, xd1)
        pr1, pa1, prob_r1, prob_a1 = apply_calibrated_gate(lr1, la1, q["T_role"], q["T_anc"], q["abstain_thresh"])
        parity_cases.append({
            "line": s.line,
            "line_kind": s.line_kind,
            "mention_idx": s.mention_idx,
            "mention_raw": m.raw,
            "duration_sec": m.duration_sec,
            "is_overnight": m.is_overnight,
            "is_cycle": m.is_cycle,
            "sparse_count": len(sp),
            "dense": [round(float(v), 4) for v in dn],
            "role_logits": [round(float(v), 5) for v in lr1[0].tolist()],
            "anchor_logits": [round(float(v), 5) for v in la1[0].tolist()],
            "pred_role": ROLE_LABELS[int(pr1[0])],
            "pred_anchor": ANCHOR_LABELS[int(pa1[0])],
            "conf_role": round(float(np.max(prob_r1[0])), 5),
        })
    OUT_PARITY.write_text(json.dumps(parity_cases, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")

    export_go_weights(
        q=q,
        weight_bytes=int(weight_bytes),
        train_count=len(tr_s),
        test_count=len(te_s),
        blind_count=len(blind),
        test_macro_f1=te_role_m["macro_f1"],
        blind_macro_f1=bl_role_m["macro_f1"],
        blind_ign_fp=bl_ign_fp,
    )

    print("\n================ ABLATION SUMMARY ================")
    print(f"Weight size (INT8 Tiny-MLP): {weight_bytes} bytes ({weight_bytes/1024:.2f} KB)")
    for name, res in [
        ("1_rule_baseline", ablation_rules),
        ("2_linear_kb", ablation_linear),
        ("3_ours_tiny_mlp_int8", report["ablation"]["3_ours_tiny_mlp_int8"]),
    ]:
        print(
            f"  {name:22s} | HeldOut Role F1={res['held_out_role']['macro_f1']:.4f} "
            f"Anc F1={res['held_out_anchor']['macro_f1']:.4f} IgnFP={res['held_out_ignore_fp']:.4f} "
            f"| Blind Role F1={res['blind_role']['macro_f1']:.4f} "
            f"Anc F1={res['blind_anchor']['macro_f1']:.4f} IgnFP={res['blind_ignore_fp']:.4f}"
        )
    print(f"Blind errors ({len(blind_errors)}):")
    for err in blind_errors:
        print(" ", err)
    print(f"Exported Go weights -> {OUT_GO}")


if __name__ == "__main__":
    main()
