#!/usr/bin/env python3
"""
Sovereign: Changelog & Release Notes Extractor
Extracts the release notes section for a given tag from CHANGELOG.md.
If the tag is not documented in CHANGELOG.md, optionally generates notes from git log.

Usage:
    python3 scripts/extract-changelog.py [options] <tag>

Options:
    --file, -f <path>    Path to CHANGELOG.md (default: CHANGELOG.md at repo root)
    --fallback-git       Generate git commit log if tag is missing in CHANGELOG.md
    --subject-only       Print only the first line / summary subject
    --body-only          Print only the body (excluding the top title line)
    --help, -h           Show this help message
"""

import sys
import os
import re
import subprocess
import argparse

SEMVER_RE = re.compile(r"^[vV]?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?$")


def strip_single_v_prefix(tag):
    if tag.startswith(("v", "V")):
        return tag[1:]
    return tag


def parse_semver(tag):
    match = SEMVER_RE.match(tag.strip())
    if not match:
        return None
    major, minor, patch = int(match.group(1)), int(match.group(2)), int(match.group(3))
    prerelease = match.group(4)
    if prerelease is None:
        return (major, minor, patch, 1, ())
    parts = []
    for part in prerelease.split("."):
        if part.isdigit():
            parts.append((0, int(part)))
        else:
            parts.append((1, part))
    return (major, minor, patch, 0, tuple(parts))


def strip_trailing_rules(text):
    lines = text.splitlines()
    while lines and (not lines[-1].strip() or re.fullmatch(r"-{3,}", lines[-1].strip())):
        lines.pop()
    return "\n".join(lines).strip()


def extract_section_from_changelog(changelog_path, tag):
    if not os.path.isfile(changelog_path):
        return None

    with open(changelog_path, "r", encoding="utf-8") as f:
        content = f.read()

    # Normalize tag by stripping only a single leading 'v'/'V'
    raw_tag = strip_single_v_prefix(tag)
    if raw_tag.startswith(("v", "V")):
        # Input had multiple leading v/V characters; require exact tag match.
        tag_pattern = rf"^##[ \t]*\[{re.escape(tag)}\](?:[ \t]*-[ \t]*([^\n]+))?[ \t]*$"
    else:
        tag_pattern = rf"^##[ \t]*\[v?{re.escape(raw_tag)}\](?:[ \t]*-[ \t]*([^\n]+))?[ \t]*$"

    match = re.search(tag_pattern, content, re.IGNORECASE | re.MULTILINE)
    if not match:
        return None

    start_idx = match.start()

    # Find the next section starting with "## [" at line start
    next_match = re.search(r"\n##[ \t]*\[", content[match.end():])
    if next_match:
        end_idx = match.end() + next_match.start()
        section_text = content[start_idx:end_idx]
    else:
        section_text = content[start_idx:]

    return strip_trailing_rules(section_text)


def resolve_git_cwd(fallback_root):
    try:
        top = subprocess.check_output(
            ["git", "rev-parse", "--show-toplevel"],
            stderr=subprocess.DEVNULL,
            text=True
        ).strip()
        if top:
            return top
    except Exception:
        pass
    return fallback_root


def generate_git_notes(tag, repo_root):
    git_cwd = resolve_git_cwd(repo_root)

    # Find previous tag ordered by SemVer rather than creator date
    try:
        tags_output = subprocess.check_output(
            ["git", "tag", "-l"],
            cwd=git_cwd,
            stderr=subprocess.DEVNULL,
            text=True
        ).strip().splitlines()
    except Exception:
        tags_output = []

    target_semver = parse_semver(tag)
    candidates = []
    for t in tags_output:
        if t == tag:
            continue
        parsed = parse_semver(t)
        if parsed is None:
            continue
        if target_semver is not None and parsed >= target_semver:
            continue
        candidates.append((parsed, t))

    candidates.sort(key=lambda item: item[0], reverse=True)
    prev_tag = candidates[0][1] if candidates else None

    if prev_tag:
        rev_range = f"{prev_tag}..HEAD"
        header = f"Changes since {prev_tag}:"
    else:
        rev_range = "HEAD"
        header = "Initial release commits:"

    try:
        log_output = subprocess.check_output(
            ["git", "log", "--no-merges", "--pretty=format:- %s (%h)", rev_range],
            cwd=git_cwd,
            stderr=subprocess.DEVNULL,
            text=True
        ).strip()
    except Exception:
        log_output = ""

    if not log_output:
        log_output = f"- Release {tag}"

    return f"## [{tag}]\n\n{header}\n\n{log_output}"


def main():
    parser = argparse.ArgumentParser(description="Extract release notes from CHANGELOG.md")
    parser.add_argument("tag", help="Release tag (e.g. v1.0.0 or v1.0.0-rc.2)")
    parser.add_argument("-f", "--file", default=None, help="Path to CHANGELOG.md")
    parser.add_argument("--fallback-git", action="store_true", help="Fallback to git log if tag not in CHANGELOG.md")
    parser.add_argument("--subject-only", action="store_true", help="Print only the subject line")
    parser.add_argument("--body-only", action="store_true", help="Print only the markdown body without top header")

    args = parser.parse_args()

    repo_root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
    changelog_path = args.file or os.path.join(resolve_git_cwd(repo_root), "CHANGELOG.md")

    section = extract_section_from_changelog(changelog_path, args.tag)

    if not section:
        if args.fallback_git:
            section = generate_git_notes(args.tag, repo_root)
        else:
            sys.stderr.write(f"Error: Tag '{args.tag}' not found in {changelog_path}\n")
            sys.exit(1)

    lines = section.splitlines()
    if args.subject_only:
        # First heading line cleaned up without surrounding [...] brackets
        if lines:
            title = lines[0].lstrip("#").strip()
            title = re.sub(r"^\[([^\]]+)\]", r"\1", title)
        else:
            title = f"Release {args.tag}"
        print(title)
    elif args.body_only:
        # Strip the header line and any trailing horizontal rules
        body_lines = lines[1:] if len(lines) > 1 else []
        body = strip_trailing_rules("\n".join(body_lines))
        print(body)
    else:
        print(section)

if __name__ == "__main__":
    main()
