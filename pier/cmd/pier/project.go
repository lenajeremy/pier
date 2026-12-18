package main

import (
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// projectInfo is what renaming, moving and deleting show of a project. The
// name is the one it has now, whichever name asked for it.
type projectInfo struct {
	Name        string
	Address     string
	URL         string
	Deployments []struct{ ID string }
}

func projectInfoOf(c config, project string) (projectInfo, error) {
	var p projectInfo
	err := call(c, http.MethodGet, "/api/projects/"+url.PathEscape(project), nil, &p)
	return p, err
}

// renameCmd gives a project another name:
//
//	pier rename NEW            the linked folder's project
//	pier rename OLD NEW        any project
//
// Production's address follows the name unless it was given one of its own,
// or --keep-address says to leave it.
func renameCmd(args []string) error {
	fs := flag.NewFlagSet("rename", flag.ExitOnError)
	projectFlag := fs.String("project", "", "the project (default: this folder's, from .pier/project.json)")
	keep := fs.Bool("keep-address", false, "leave production where it is")
	move := fs.Bool("move-address", false, "move production to the new name, even from an address you chose")
	fs.Parse(reorder(args, map[string]bool{"project": true}))
	if *keep && *move {
		return errors.New("use one of --keep-address and --move-address")
	}
	to := fs.Arg(0)
	switch {
	case fs.NArg() == 2 && *projectFlag == "":
		*projectFlag, to = fs.Arg(0), fs.Arg(1)
	case fs.NArg() != 1:
		return errors.New("say the new name: pier rename NEW, or pier rename OLD NEW")
	}
	c, project, err := projectFor(*projectFlag)
	if err != nil {
		return err
	}
	if err := mayChange(c, "rename projects"); err != nil {
		return err
	}
	before, err := projectInfoOf(c, project)
	if err != nil {
		return err
	}
	body := map[string]any{"name": to}
	if *keep || *move {
		body["move_address"] = *move
	}
	var res struct {
		Name       string
		Address    string
		URL        string
		OldAddress string `json:"old_address"`
	}
	if err := callWith("Renaming "+before.Name, c, http.MethodPut, "/api/projects/"+url.PathEscape(project)+"/name", body, &res); err != nil {
		return err
	}
	relink(c, res.Name, project, before.Name)
	if before.Name == res.Name && res.Address == res.OldAddress {
		fmt.Printf("It's called %s already.\n", res.Name)
		return nil
	}
	fmt.Printf("%s %s is called %s now.\n", tick(), before.Name, res.Name)
	if res.Address != res.OldAddress {
		fmt.Printf("  Production moved to %s. %s has stopped.\n", res.URL, res.OldAddress)
	} else {
		fmt.Printf("  Production is still at %s.\n", res.URL)
	}
	return nil
}

// addressCmd shows or changes where production is under the server's domain:
//
//	pier address               where it is
//	pier address NAME          move it to NAME.<domain>
//	pier address --reset       back to the project's own name
func addressCmd(args []string) error {
	fs := flag.NewFlagSet("address", flag.ExitOnError)
	projectFlag := fs.String("project", "", "the project (default: this folder's, from .pier/project.json)")
	reset := fs.Bool("reset", false, "go back to the project's own name")
	fs.Parse(reorder(args, map[string]bool{"project": true}))
	if fs.NArg() > 1 || (*reset && fs.NArg() > 0) {
		return errors.New("say one name: pier address NAME")
	}
	c, project, err := projectFor(*projectFlag)
	if err != nil {
		return err
	}
	before, err := projectInfoOf(c, project)
	if err != nil {
		return err
	}
	if fs.NArg() == 0 && !*reset {
		fmt.Println(before.URL)
		return nil
	}
	if err := mayChange(c, "change a project's address"); err != nil {
		return err
	}
	var res struct{ Host, URL string }
	if err := callWith("Moving "+before.Name, c, http.MethodPut, "/api/projects/"+url.PathEscape(project)+"/address", map[string]string{"subdomain": fs.Arg(0)}, &res); err != nil {
		return err
	}
	if res.Host == before.Address {
		fmt.Printf("%s is at %s already.\n", before.Name, res.URL)
		return nil
	}
	fmt.Printf("%s %s moved to %s. %s has stopped.\n", tick(), before.Name, res.URL, before.Address)
	return nil
}

// deleteCmd deletes a project and everything it has. At a terminal it asks
// for the project's name first; anywhere else it takes the name and --yes.
func deleteCmd(args []string) error {
	fs := flag.NewFlagSet("delete", flag.ExitOnError)
	projectFlag := fs.String("project", "", "the project (default: this folder's, from .pier/project.json)")
	yes := fs.Bool("yes", false, "don't ask; needs the project's name")
	fs.Parse(reorder(args, map[string]bool{"project": true}))
	if fs.NArg() > 1 || (fs.NArg() == 1 && *projectFlag != "") {
		return errors.New("say one project: pier delete PROJECT")
	}
	if fs.NArg() == 1 {
		*projectFlag = fs.Arg(0)
	}
	// Nothing is deleted unasked because of where a script happened to run.
	if *projectFlag == "" && (*yes || !interactive()) {
		return errors.New("say which project: pier delete PROJECT --yes")
	}
	if !*yes && !interactive() {
		return fmt.Errorf("deleting a project can't be undone; add --yes: pier delete %s --yes", *projectFlag)
	}
	c, project, err := projectFor(*projectFlag)
	if err != nil {
		return err
	}
	if err := mayChange(c, "delete projects"); err != nil {
		return err
	}
	p, err := projectInfoOf(c, project)
	if err != nil {
		return err
	}
	if !*yes {
		fmt.Printf("This deletes %s for good:\n%s", p.Name, deleted(c, p))
		answer, err := ask("Type its name to delete it: ")
		if err != nil || answer != p.Name {
			return errors.New("not deleted")
		}
		project = p.Name
	}
	// With --yes the name goes to pierd as it was typed, which refuses one
	// the project no longer has.
	if err := callWith("Deleting "+p.Name, c, http.MethodDelete, "/api/projects/"+url.PathEscape(project), nil, nil); err != nil {
		return err
	}
	relink(c, "", project, p.Name)
	fmt.Printf("%s Deleted %s.\n", tick(), p.Name)
	return nil
}

// deleted lists what goes with a project, a line each.
func deleted(c config, p projectInfo) string {
	var b strings.Builder
	line := func(s string) { b.WriteString("  " + s + "\n") }
	line(p.Address + " and every preview")
	if n := len(p.Deployments); n > 0 {
		line(plural(n, "deployment") + ", with their logs, variables and domains")
	}
	base := "/api/projects/" + url.PathEscape(p.Name)
	var db struct{ Database *struct{ Project string } }
	if call(c, http.MethodGet, base+"/database", nil, &db) == nil && db.Database != nil {
		line("its database")
	}
	var st struct{ Buckets []struct{ Name string } }
	if call(c, http.MethodGet, base+"/storage", nil, &st) == nil && len(st.Buckets) > 0 {
		line("every file in " + plural(len(st.Buckets), "bucket"))
	}
	return b.String()
}

// relink keeps this folder's link right after its project was renamed, or
// removes it, with now empty, after the project was deleted. A folder
// linked to another project, or to another server, is left alone.
func relink(c config, now string, was ...string) {
	l, err := readLink(".")
	if err != nil || (l.Server != "" && l.Server != c.Server) {
		return
	}
	for _, name := range was {
		if l.Project != name {
			continue
		}
		if now != "" {
			l.Project = now
			writeLink(".", l)
			return
		}
		os.Remove(filepath.Join(".pier", "project.json"))
		os.Remove(".pier") // only goes if it's empty
		return
	}
}
