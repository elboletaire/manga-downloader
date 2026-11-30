# Contributing

Pull requests are welcome. The README says how they're reviewed, and
[`AGENTS.md`](AGENTS.md) holds the project's conventions, for people and coding
agents alike.

## Commits

- **You are the author of every commit**, with your own `user.name` and
  `user.email`. An AI tool can help write the change, but it's never the
  commit's author, and commits carry no `Co-authored-by` trailer for it. You
  answer for the change.
- Use [Conventional Commits](https://www.conventionalcommits.org/)
  (`feat(gui): …`, `fix(<site>): …`, `docs: …`).
- `master` only takes signed commits. You don't need to sign yours: pull
  requests are squash-merged, and GitHub signs the squashed commit.

## Fixing a pull request

Fix it in place: push more commits, or rebase and force-push the same branch.
Don't open a new pull request for it, as that loses the review. For example,
to make yourself the author of every commit:

```sh
git rebase --exec 'git commit --amend --no-edit --reset-author' upstream/master
git push --force-with-lease
```

(`upstream` being your remote for this repository.)
