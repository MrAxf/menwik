package agents

// instructions is the section added to each agent's instructions file.
const instructions = `## menwik

This project keeps its wiki and the shared memory of its coding agents in menwik, served by the ` + "`menwik`" + ` MCP server.

- Before you start, search what is already known with ` + "`wiki_search`" + ` and read the relevant pages with ` + "`wiki_read`" + `.
- Record what you discover or decide as memory notes with ` + "`memory_add`" + `, inside a goal when the work has one (` + "`goal_create`" + `, ` + "`goal_get`" + `).
- Document stable knowledge in the wiki with ` + "`wiki_write`" + `, passing the version you read as ` + "`expected_version`" + `.`
