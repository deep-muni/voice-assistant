"""Which tools a hidden session may only use after the user's approval."""
POSTING_TOOLS = ["mcp__azure-devops__repo_pull_request_thread_write", "mcp__azure-devops__repo_reply_to_comment",
                 "mcp__azure-devops__repo_create_pull_request_thread"]
CHANGING_TOOLS = ["Bash(git push *)", "Bash(git commit *)", "Bash(git checkout *)", "Bash(git switch *)", "Bash(but *)",
                  "Bash(az *)", "mcp__azure-devops__repo_create_pull_request", "mcp__azure-devops__repo_update_pull_request",
                  "mcp__azure-devops__repo_update_pull_request_thread", "mcp__azure-devops__repo_pull_request_write",
                  "mcp__azure-devops__repo_file_write", "mcp__azure-devops__repo_create_branch",
                  "mcp__azure-devops__wit_create_work_item", "mcp__azure-devops__wit_update_work_item",
                  "mcp__azure-devops__wit_work_item_write", "mcp__azure-devops__wit_work_item_comment_write",
                  "mcp__azure-devops__wit_work_item_link_write", "mcp__azure-devops__pipelines_write"]
IRREVERSIBLE = ["Bash(rm *)", "Bash(sudo *)", "Bash(git reset *)", "Bash(git clean *)", "Bash(git stash *)", "Bash(gh *)",
                "Bash(kubectl *)", "Bash(terraform *)"]
ANY_AZURE_COMMAND = "Bash(az *)"
AZURE_WRITES = [f"Bash(az * {verb} *)" for verb in ("create", "update", "delete", "set-vote", "add", "remove", "set", "invoke", "run")]
BY_VOICE = "By voice:"
