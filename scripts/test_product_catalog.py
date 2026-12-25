"""Contract checks for the requirements ledger, not tests of product behavior."""
import csv
import io
import unittest
from html.parser import HTMLParser
from unittest.mock import patch

import product_catalog as catalog


class Index(HTMLParser):
    def __init__(self):
        super().__init__()
        self.ids = []
        self.links = set()

    def handle_starttag(self, tag, attrs):
        data = dict(attrs)
        if "id" in data:
            self.ids.append(data["id"])
        if tag == "a":
            self.links.add(data["href"].removeprefix("#"))


class ProductCatalogTest(unittest.TestCase):
    def test_reverse_index_and_links(self):
        md, sheet = catalog.render()
        index = Index()
        index.feed(catalog.page(md))
        self.assertEqual(len(index.ids), len(set(index.ids)))
        self.assertFalse(index.links.difference(index.ids))
        self.assertTrue({f"Q{i}" for i in range(1,166)}.issubset(index.ids))
        rows = list(csv.DictReader(io.StringIO(sheet)))
        self.assertEqual(len(rows),len(catalog.inputs()[4]))
        self.assertEqual(len({r["条件ID"] for r in rows}),len(rows))
        self.assertIn("不一致",next(r["仕様の証拠"] for r in rows if r["条件ID"]=="AC-19c"))
        self.assertFalse(any(r["成果"]!="未評価" for r in rows))

    def rejected(self, name, before, after):
        source = catalog.BASE/name
        text = catalog.read(source)
        self.assertIn(before,text)
        read = catalog.read
        def mutate(path):
            return text.replace(before,after) if path==source else read(path)
        with patch.object(catalog,"read",mutate), self.assertRaises(ValueError):
            catalog.render()

    def test_mutations(self):
        self.rejected("catalog.txt", " 152|", "|")
        self.rejected("catalog.txt", "N11|G3", "N11|G9")
        self.rejected("journey.txt", "19c 21a", "99c 21a")
        self.rejected("evidence.txt", "AC-19c", "AC-77a")
        self.rejected("catalog.txt", "N12|G3", "N11|G3")
        self.rejected("catalog.txt", "a|8 18 19|", "a|8 18 19 156|")


if __name__ == "__main__":
    unittest.main()
