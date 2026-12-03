"""
Exact match verification tests for PhraseExpress BCA protocol import.
Tests character-for-character, word-for-word equality against the three benchmarks:
- 1 - норма.txt
- 2 - вариант патологии.txt
- 3 - вариант патологии.txt
"""

import os
from pathlib import Path
import pytest

from typeflow.core.phrase_importer import (
    import_phrase_express,
    import_phrase_express_file,
    parse_phrase_tokens,
    parse_macro_args,
)
from typeflow.core.template_engine import render_template, check_condition


def get_fixture_path(filename: str) -> Path:
    """Find file in Desktop or in tests/fixtures."""
    desktop_path = Path("C:/Users/User/Desktop") / filename
    if desktop_path.exists():
        return desktop_path
    local_path = Path(__file__).parent / "fixtures" / filename
    if local_path.exists():
        return local_path
    raise FileNotFoundError(f"Fixture file not found: {filename}")


@pytest.fixture
def bca_template():
    bca_file = get_fixture_path("бца.txt")
    return import_phrase_express_file(str(bca_file), title="КТ-ангиография БЦА", trigger="бца")


@pytest.fixture
def benchmark1_text():
    with open(get_fixture_path("1 - норма.txt"), "r", encoding="utf-8") as f:
        return f.read()


@pytest.fixture
def benchmark2_text():
    with open(get_fixture_path("2 - вариант патологии.txt"), "r", encoding="utf-8") as f:
        return f.read()


@pytest.fixture
def benchmark3_text():
    with open(get_fixture_path("3 - вариант патологии.txt"), "r", encoding="utf-8") as f:
        return f.read()


def test_bca_template_structure(bca_template):
    """Verify imported template metadata and block composition."""
    assert bca_template.title == "КТ-ангиография БЦА"
    assert bca_template.trigger == "бца"
    assert len(bca_template.blocks) == 58

    # Block types distribution
    types = [b.type for b in bca_template.blocks]
    assert types.count("text") == 17
    assert types.count("date") == 1
    assert types.count("input") == 5
    assert types.count("radio") == 32
    assert types.count("matrix_checkbox") == 1
    assert types.count("matrix_radio") == 2

    # Check date block
    date_blocks = [b for b in bca_template.blocks if b.type == "date"]
    assert len(date_blocks) == 1
    assert date_blocks[0].format == "%d.%m.%Y"

    # Check study time auto_time_format
    time_block = next(b for b in bca_template.blocks if b.id == "Study time")
    assert time_block.type == "input"
    assert time_block.auto_time_format is True
    assert time_block.required is True

    # Check matrix checkbox block
    osa_block = next(b for b in bca_template.blocks if b.id == "ОБЩИЕ СОННЫЕ АРТЕРИИ")
    assert osa_block.type == "matrix_checkbox"
    assert "П ОСА" in osa_block.rows
    assert "Л ОСА" in osa_block.rows
    assert "ПРАВАЯ ОСА: без особенностей" in osa_block.row_empty_vals.values()
    assert osa_block.row_enum == "\n"

    # Check matrix radio block
    kinking_block = next(b for b in bca_template.blocks if b.id == "Какие извитости справа?")
    assert kinking_block.type == "matrix_radio"
    assert "С-образная" in kinking_block.rows
    assert "S-образная" in kinking_block.rows
    assert kinking_block.show_if == {"field_id": "Есть извитости правой ВСА?", "equals": "да, извитости есть справа"}


def test_bca_visgroups_hidden_by_default(bca_template):
    """
    Ensure all -visgroup blocks are hidden by default when opening the form,
    and only appear when the specific trigger option is selected.
    """
    conditional_blocks = [b for b in bca_template.blocks if b.show_if]
    assert len(conditional_blocks) > 0

    # Default values dictionary
    default_values = {}
    for b in bca_template.blocks:
        if b.type == "radio":
            default_values[b.id] = b.default
        elif b.type == "input":
            default_values[b.id] = b.default

    # Every conditional block MUST be hidden under default values
    for b in conditional_blocks:
        is_visible = check_condition(b, default_values)
        assert not is_visible, f"Block '{b.label or b.id}' should be hidden by default!"

    # Verify conditional appearance on selection
    stenosis_block = next(b for b in bca_template.blocks if b.id == "Выраженность стеноза правой ПклА")
    assert not check_condition(stenosis_block, default_values)

    # Change parent radio to triggering value
    default_values["Правая ПклА изменена?"] = "правая ПклА стенозирована"
    assert check_condition(stenosis_block, default_values) is True


def test_bca_benchmark_1_exact_match(bca_template, benchmark1_text):
    """
    Verify 100% exact character-by-character match for Benchmark 1 (Норма).
    """
    values = {
        "Date": "17.11.2026",
        "Study time": "13:31",
        "Dose": "3,13",
        "Volume": "60",
    }
    rendered = render_template(bca_template.blocks, values)
    assert rendered == benchmark1_text, "Benchmark 1 (Норма) output does not match word-for-word!"


def test_bca_benchmark_2_exact_match(bca_template, benchmark2_text):
    """
    Verify 100% exact character-by-character match for Benchmark 2 (Патология 1).
    Tests auto_time_format conversion (1431 -> 14:31), matrix selections, and NASCET input.
    """
    values = {
        "Date": "17.11.2026",
        "Study time": "1431",  # auto_time_format converts 1431 to 14:31
        "Dose": "3,13",
        "Volume": "60",
        "Дуга аорты изменена?": "атеросклероз",
        "Правая ПклА изменена?": "без значимого стеноза",
        "Левая ПклА изменена?": "без значимого стеноза",
        "Правая ПА изменена?": "правая ПА аплазирована",
        "Уровень аплазии правой ПА": "на всем протяжении",
        "Левая ПА изменена?": "левая ПА аплазирована",
        "Уровень аплазии левой ПА": "на уровне V4-сегмента",
        "Базилярная артерия изменена?": "фузиформная",
        "ОБЩИЕ СОННЫЕ АРТЕРИИ": {
            "П ОСА": ["б/стеноза"],
            "Л ОСА": ["б/стеноза"],
        },
        "Есть стеноз правой ВСА?": "справа есть АСБ, нет стеноза",
        "Есть извитости правой ВСА?": "да, извитости есть справа",
        "Какие извитости справа?": {
            "С-образная": "с кинкингом",
        },
        "Есть стеноз левой ВСА?": "слева есть АСБ, есть стеноз",
        "Уровень стеноза NASCET слева?": "в луковице",
        "Дописывает % NASCET слева": "25% (NASCET); ",
        "Есть извитости левой ВСА?": "да, извитости есть слева",
        "Какие извитости слева?": {
            "S-образная": "с кинкингами",
        },
        "Виллизиев круг": "гипоплазия",
        "Окклюзия": "окклюзия М1 слева",
        "Аневризмы и АВМ": "аневризма",
    }
    rendered = render_template(bca_template.blocks, values)
    assert rendered == benchmark2_text, "Benchmark 2 (Патология 1) output does not match word-for-word!"


def test_bca_benchmark_3_exact_match(bca_template, benchmark3_text):
    """
    Verify 100% exact character-by-character match for Benchmark 3 (Патология 2).
    Tests severe stenosis, occlusion levels, fenestration, and AVM.
    """
    values = {
        "Date": "17.11.2026",
        "Study time": "14:51",
        "Dose": "3,13",
        "Volume": "60",
        "Дуга аорты изменена?": "атеросклероз",
        "Правая ПклА изменена?": "правая ПклА стенозирована",
        "Выраженность стеноза правой ПклА": "70%",
        "Левая ПклА изменена?": "левая ПклА стенозирована",
        "Выраженность стеноза левой ПклА": "окклюзия",
        "Правая ПА изменена?": "правая ПА окклюзирована",
        "Уровень окклюзии правой ПА": "на уровне V3-сегмента",
        "Левая ПА изменена?": "левая ПА субокклюзирована",
        "Уровень субокклюзии левой ПА": "на уровне V4-сегмента",
        "Базилярная артерия изменена?": "фенестрация",
        "ОБЩИЕ СОННЫЕ АРТЕРИИ": {
            "П ОСА": ["сред 50%"],
            "Л ОСА": ["верх 30% "],
        },
        "Есть стеноз правой ВСА?": "справа окклюзия",
        "Уровень окклюзии справа?": "субкраниально",
        "Есть извитости правой ВСА?": "да, извитости есть справа",
        "Какие извитости справа?": {
            "С-образная": "без перегибов; ",
        },
        "Есть стеноз левой ВСА?": "слева есть АСБ, есть стеноз",
        "Уровень стеноза NASCET слева?": "в луковице",
        "Дописывает % NASCET слева": "45% (NASCET); ",
        "Есть извитости левой ВСА?": "да, извитости есть слева",
        "Какие извитости слева?": {
            "С-образная": "с кинкингами",
        },
        "Виллизиев круг": "гипоплазия",
        "Окклюзия": "окклюзия М2 слева",
        "Аневризмы и АВМ": "АВМ",
    }
    rendered = render_template(bca_template.blocks, values)
    assert rendered == benchmark3_text, "Benchmark 3 (Патология 2) output does not match word-for-word!"
