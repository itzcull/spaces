{
  base.directories = [ "repos" "scratch" ];
  maintenance = {
    skills.space-maintenance = builtins.readFile ./templates/SKILL.md;
    policies.space = builtins.readFile ./templates/space.md;
  };
  domain.directories = [ "decisions" "documents" "meetings" "domains" ];
  knowledge.directories = map (path: "knowledge/" + path) [ "decisions" "domain" "meetings" "journal" ];
}
