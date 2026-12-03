"""
PhraseExpress to TypeFlow Template Importer.

Converts PhraseExpress template text syntax into TypeFlow Template and Block schema:
- {#datetime -f dd.mm.yyyy ...} -> block date
- {#forminput -type 0 ... -embeddata ...} -> block input (with auto_time_format)
- {#forminput -type 6 ... -visgroup ...} -> block radio + show_if condition
- {#forminput -type 2 ...} and -type 3 -> matrix_checkbox and matrix_radio
- Preserves exact punctuation, whitespace, and formatting.
"""

import base64
import os
import re
import uuid
from typing import Any, Dict, List, Optional, Set, Tuple

from typeflow.core.models import Block, Template
from typeflow.core.template_engine import normalize_date_format


def parse_phrase_tokens(text: str) -> List[Tuple[str, str]]:
    """
    Split PhraseExpress template text into sequential tokens:
    ('text', text_content) and ('macro', macro_content).
    Correctly handles nested braces within macros.
    """
    tokens: List[Tuple[str, str]] = []
    i = 0
    n = len(text)
    last_text: List[str] = []

    while i < n:
        if text[i : i + 2] == "{#":
            if last_text:
                tokens.append(("text", "".join(last_text)))
                last_text = []

            start = i
            depth = 0
            while i < n:
                if text[i] == "{":
                    depth += 1
                elif text[i] == "}":
                    depth -= 1
                    if depth == 0:
                        i += 1
                        break
                i += 1
            tokens.append(("macro", text[start:i]))
        else:
            last_text.append(text[i])
            i += 1

    if last_text:
        tokens.append(("text", "".join(last_text)))

    return tokens


def parse_macro_args(macro_str: str) -> Tuple[str, Dict[str, str], Set[str]]:
    """
    Parse a single PhraseExpress macro:
    '{#command -arg1 val1 -arg2 val2 -flag ...}'
    Returns (command, args_dict, flags_set).
    Accurately handles nested braces, whitespace, and empty arguments.
    """
    inner = macro_str[2:-1].strip()
    parts = inner.split(None, 1)
    cmd = parts[0]
    rest = parts[1] if len(parts) > 1 else ""

    tokens: List[str] = []
    i = 0
    n = len(rest)
    cur: List[str] = []
    depth = 0

    while i < n:
        ch = rest[i]
        if ch == "{":
            depth += 1
            cur.append(ch)
            i += 1
        elif ch == "}":
            depth -= 1
            cur.append(ch)
            i += 1
        elif ch == "-" and depth == 0 and (i == 0 or rest[i - 1].isspace()):
            if cur:
                val = "".join(cur)
                if val.endswith(" "):
                    val = val[:-1]
                tokens.append(val)
                cur = []
            cur.append("-")
            i += 1
        else:
            cur.append(ch)
            i += 1

    if cur:
        val = "".join(cur)
        tokens.append(val)

    args: Dict[str, str] = {}
    flags: Set[str] = set()

    for tok in tokens:
        if not tok.startswith("-"):
            continue
        sp = tok[1:].split(None, 1)
        k = sp[0]
        v = sp[1] if len(sp) > 1 else ""
        if k in ("required",):
            flags.add(k)
        else:
            args[k] = v

    return cmd, args, flags


def import_phrase_express(
    content: str,
    title: str = "",
    trigger: str = "",
    folder_id: Optional[str] = None,
    template_id: Optional[str] = None,
) -> Template:
    """
    Convert PhraseExpress template syntax string into a TypeFlow Template model.
    """
    tokens = parse_phrase_tokens(content)
    blocks: List[Block] = []
    parent_items_map: Dict[str, str] = {}  # option_label -> parent_block_id

    for idx, (token_type, token_content) in enumerate(tokens):
        if token_type == "text":
            blocks.append(
                Block(
                    id=f"b_text_{idx}",
                    type="text",
                    content=token_content,
                )
            )

        elif token_type == "macro":
            cmd, args, flags = parse_macro_args(token_content)
            var_name = args.get("variablename", "").strip()
            label = args.get("text", var_name).strip()
            b_id = var_name or label or f"b_macro_{idx}"
            visgroup = args.get("visgroup", "").strip()

            if cmd == "datetime":
                fmt = args.get("f", "dd.mm.yyyy")
                norm_fmt = normalize_date_format(fmt)
                blocks.append(
                    Block(
                        id=b_id,
                        type="date",
                        format=norm_fmt,
                        label=label or "Дата",
                    )
                )

            elif cmd == "forminput":
                input_type_code = args.get("type", "0").strip()

                if input_type_code == "0":
                    embed = args.get("embeddata", "")
                    auto_time = False
                    if embed:
                        try:
                            decoded = base64.b64decode(embed).decode(
                                "utf-8", errors="ignore"
                            )
                            if "replace" in decoded and ":" in decoded:
                                auto_time = True
                        except Exception:
                            pass

                    # Detect time inputs by label or variablename
                    check_str = f"{label} {var_name}".lower()
                    if "время" in check_str or "time" in check_str:
                        auto_time = True

                    b = Block(
                        id=b_id,
                        type="input",
                        label=label,
                        default=args.get("def", ""),
                        required="required" in flags,
                        auto_time_format=auto_time,
                    )
                    if visgroup:
                        b.show_if = {"visgroup": visgroup}
                    blocks.append(b)

                elif input_type_code == "6":
                    items_str = args.get("items", "")
                    items = items_str.split("|") if items_str else []
                    vals_str = args.get("vals", "")
                    vals = vals_str.split("|") if vals_str else []

                    options: List[Dict[str, str]] = []
                    for i_idx, item in enumerate(items):
                        out_v = vals[i_idx] if i_idx < len(vals) else ""
                        options.append({"label": item, "output": out_v})
                        parent_items_map[item.strip()] = b_id

                    # Determine default selection
                    def_arg = args.get("def", "")
                    default_choice = items[0] if items else ""
                    if def_arg:
                        for i_idx, item in enumerate(items):
                            out_v = vals[i_idx] if i_idx < len(vals) else ""
                            if def_arg in (item, out_v):
                                default_choice = item
                                break

                    b = Block(
                        id=b_id,
                        type="radio",
                        label=label,
                        options=options,
                        default=default_choice,
                    )
                    if visgroup:
                        b.show_if = {"visgroup": visgroup}
                    blocks.append(b)

                elif input_type_code in ("2", "3"):
                    m_type = (
                        "matrix_checkbox"
                        if input_type_code == "2"
                        else "matrix_radio"
                    )
                    items_str = args.get("items", "")
                    cols = items_str.split("|") if items_str else []
                    vals_str = args.get("vals", "")
                    col_vals = vals_str.split("|") if vals_str else []

                    rowlabels_str = args.get("rowlabels", "")
                    rows = rowlabels_str.split("|") if rowlabels_str else []
                    rowvals_str = args.get("rowvals", "")
                    row_prefixes = (
                        rowvals_str.split("|") if rowvals_str else []
                    )

                    vals_dict: Dict[str, Dict[str, str]] = {}
                    for r_idx, r in enumerate(rows):
                        r_pre = (
                            row_prefixes[r_idx]
                            if r_idx < len(row_prefixes)
                            else ""
                        )
                        vals_dict[r] = {}
                        for c_idx, c in enumerate(cols):
                            c_val = (
                                col_vals[c_idx]
                                if c_idx < len(col_vals)
                                else c
                            )
                            comb = f"{r_pre}{c_val}"
                            vals_dict[r][c] = comb
                            if c.strip() != c:
                                vals_dict[r][c.strip()] = comb

                    rowempty_str = args.get("rowemptyvals", "")
                    if rowempty_str:
                        re_vals = rowempty_str.split("|")
                        row_empty_dict = {
                            rows[idx]: re_vals[idx] if idx < len(re_vals) else ""
                            for idx in range(len(rows))
                        }
                    else:
                        row_empty_dict = {}

                    rowenum_val = "\n"
                    if "rowenum" in args:
                        re_arg = args["rowenum"]
                        if "{#asc 13" in re_arg or "{#asc 10" in re_arg:
                            rowenum_val = "\n"
                        else:
                            rowenum_val = re_arg

                    enum_val = args.get("enum", ", ")
                    lastenum_val = args.get("lastenum", ", ")

                    b = Block(
                        id=b_id,
                        type=m_type,
                        label=label,
                        rows=rows,
                        cols=cols,
                        vals=vals_dict,
                        row_empty_vals=row_empty_dict,
                        row_enum=rowenum_val,
                        enum=enum_val,
                        last_enum=lastenum_val,
                    )
                    if visgroup:
                        b.show_if = {"visgroup": visgroup}
                    blocks.append(b)

    # Second pass: resolve show_if visgroups to parent block_id
    for b in blocks:
        if hasattr(b, "show_if") and b.show_if and "visgroup" in b.show_if:
            vg = b.show_if["visgroup"]
            parent_id = parent_items_map.get(vg.strip())
            if parent_id:
                b.show_if = {"field_id": parent_id, "equals": vg.strip()}
            else:
                b.show_if = None

    final_id = template_id or str(uuid.uuid4())
    final_title = title or "Импортированный шаблон"
    final_trigger = trigger or ""

    return Template(
        id=final_id,
        title=final_title,
        folder_id=folder_id,
        trigger=final_trigger,
        blocks=blocks,
    )


def import_phrase_express_file(
    filepath: str,
    title: Optional[str] = None,
    trigger: Optional[str] = None,
    folder_id: Optional[str] = None,
    template_id: Optional[str] = None,
    encoding: Optional[str] = None,
) -> Template:
    """
    Read PhraseExpress .txt file and return converted Template.
    Supports auto-detection of UTF-8, CP1251, and other Windows encodings.
    """
    with open(filepath, "rb") as f:
        raw = f.read()

    content = ""
    if encoding and encoding != "auto":
        try:
            content = raw.decode(encoding)
        except UnicodeDecodeError:
            content = ""

    if not content:
        for enc in ("utf-8-sig", "utf-8", "cp1251", "latin1"):
            try:
                content = raw.decode(enc)
                break
            except UnicodeDecodeError:
                continue

    if not content and raw:
        content = raw.decode("utf-8", errors="replace")

    # Normalize line endings to standard '\n'
    content = content.replace("\r\n", "\n")

    base_name = os.path.splitext(os.path.basename(filepath))[0]
    final_title = title or base_name
    final_trigger = trigger if trigger is not None else base_name.lower().replace(" ", "")

    return import_phrase_express(
        content=content,
        title=final_title,
        trigger=final_trigger,
        folder_id=folder_id,
        template_id=template_id,
    )
