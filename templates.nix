{
  base.directories = [ "repos" "scratch" ];
  maintenance = {
    skills.space-maintenance = builtins.readFile ./cli/templates/SKILL.md;
    policies.space = builtins.readFile ./cli/templates/space.md;
  };
  domain.directories = [ "decisions" "documents" "meetings" "domains" ];
  knowledge.directories = map (path: "knowledge/" + path) [ "decisions" "domain" "meetings" "journal" ];
}
