package main

import (
	"flag"
	"fmt"
	"os"
	"os/signal"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/db-tech-uk/go-logger/logger"
	_ "github.com/go-sql-driver/mysql"

	"go-uk-maps/api"
	"go-uk-maps/basemap"
	"go-uk-maps/database"
	"go-uk-maps/globvar"
	"go-uk-maps/labelblocks"
	"go-uk-maps/sources"
	"go-uk-maps/zoomstack"
)

var (
	start time.Time = time.Now()

	dbengine  string = "pgsql"
	dbhost    string = "localhost"
	dbport    string // default per engine: see defaultPort
	dbuser    string = "osdata"
	dbpass    string = "osdata"
	dbschema  string = "osdata"
	dbfolder  string = "db"
	httpport  string = "8080"
	dbtimeout int    = 10
)

func main() {
	// Define and parse flags
	var v, vv, vvv bool
	flag.BoolVar(&v, "v", false, "APP level log verbosity override")
	flag.BoolVar(&vv, "vv", false, "DEBUG level log verbosity override")
	flag.BoolVar(&vvv, "vvv", false, "INTERNAL level log verbosity override")

	// Database
	flag.StringVar(&dbengine, "dbengine", dbengine, "the database engine mysql/sqlite/pgsql")
	flag.StringVar(&dbhost, "dbhost", dbhost, "the database host")
	flag.StringVar(&dbport, "dbport", dbport, "the database port (default 3308 for mysql, the maps instance, and 5432 for pgsql)")
	flag.StringVar(&dbuser, "dbuser", dbuser, "the database username")
	flag.StringVar(&dbpass, "dbpass", dbpass, "the database password")
	flag.StringVar(&dbschema, "dbschema", dbschema, "the base database schema")
	flag.StringVar(&dbfolder, "dbfolder", dbfolder, "the storage folder for flatfile database eg. sqlite")
	flag.StringVar(&httpport, "httpport", httpport, "the port to serve HTTP on")

	// Label blocks (see package labelblocks)
	var labelsPrewarm string
	var labelsClear bool
	labelsWorkers := 4
	flag.StringVar(&labelsPrewarm, "labels-prewarm", "", "decide and store the labels of an area, minE,minN,maxE,maxN (National Grid metres), or all (the 100km squares with data), then exit")
	flag.IntVar(&labelsWorkers, "labels-workers", labelsWorkers, "label blocks decided at once by -labels-prewarm")
	flag.BoolVar(&labelsClear, "labels-clear", false, "forget the stored label blocks of -labels-source (after importing its map data again), then exit")
	labelsSource := basemap.District.ID
	flag.StringVar(&labelsSource, "labels-source", labelsSource, "the basemap whose labels -labels-prewarm and -labels-clear work on: "+strings.Join(profileIDs(), ", "))

	var sourcesFile string
	flag.StringVar(&sourcesFile, "sources", "", "a JSON file listing the map sources to serve (see resources/sources.example.json); without it, the District map alone")

	flag.Parse()

	if dbport == "" {
		dbport = defaultPort(dbengine)
	}

	// Database
	dbConfig := database.Config{
		Engine:        dbengine,
		Host:          dbhost,
		Port:          dbport,
		User:          dbuser,
		Pass:          dbpass,
		Schema:        dbschema,
		StorageFolder: dbfolder,
		Timeout:       dbtimeout,

		// the spatial index is used only if every basemap's tables have it
		SpatialLayers: append(basemap.Tables(), zoomstack.Tables()...),
	}

	// Start our logger before anything logs: until logger.Start runs, ERROR and
	// FATAL messages block forever on a nil channel and the rest are dropped.
	var vbs logger.LogLvl
	switch {
	case vvv:
		vbs = logger.LVL_INTERNAL
	case vv:
		vbs = logger.LVL_DEBUG
	case v:
		vbs = logger.LVL_APP
	}
	logger.Start(vbs)

	// Map sources, checked before connecting so a bad file fails fast. The
	// problems go to stderr, since without -v the logger shows only FATAL.
	defs := sources.Default()
	if sourcesFile != "" {
		var err error
		if defs, err = sources.Load(sourcesFile); err != nil {
			fmt.Fprintf(os.Stderr, "-sources %s:\n%v\n", sourcesFile, err)
			logger.Stop()
			os.Exit(2)
		}
	}

	if !slices.Contains(profileIDs(), labelsSource) {
		fmt.Fprintf(os.Stderr, "-labels-source %q: the basemaps with labels are %s\n", labelsSource, strings.Join(profileIDs(), ", "))
		logger.Stop()
		os.Exit(2)
	}

	db := database.Start(dbConfig)

	if labelsClear || labelsPrewarm != "" {
		os.Exit(runLabels(db, labelsSource, labelsClear, labelsPrewarm, labelsWorkers))
	}

	// Start our api
	api.HttpPort = httpport
	if err := api.Start(db, defs); err != nil {
		logger.Log(logger.LVL_ERROR, fmt.Sprintf("starting the api: %v", err))
		logger.Stop()
		os.Exit(1)
	}

	// Plan for a graceful exit
	gracefulExit()
}

// labelSet is a basemap's label service and how to prewarm it: the zooms
// its labels are decided at, and a filter for the areas with its data.
type labelSet struct {
	name    string
	blocks  *labelblocks.Service
	zooms   []float64
	include func(minE, minN, maxE, maxN float64) bool
}

// labelsOf is the label set of a basemap with labels (see profileIDs).
func labelsOf(db database.StorageEngine, source string) (labelSet, error) {
	if source == zoomstack.LabelNamespace {
		r, err := zoomstack.New(db)
		if err != nil {
			return labelSet{}, err
		}

		// labels are decided at each zoom; those of zooms 16 and 17 when
		// first viewed
		var zooms []float64
		for z := zoomstack.MinZoom; z <= labelPrewarmMaxZoom; z++ {
			zooms = append(zooms, zoomstack.LabelZoom(z))
		}

		return labelSet{"Zoomstack", r.Labels(), zooms, labelblocks.DataSquaresIn(db, "zoomstack_land")}, nil
	}

	profile := basemap.Profiles[source]

	// labels are decided at one zoom for every zoom
	return labelSet{profile.Name, labelblocks.New(db, profile), []float64{labelblocks.LabelZoom}, labelblocks.DataSquares(db, profile)}, nil
}

// labelPrewarmMaxZoom is the deepest zoom Zoomstack's labels are prewarmed
// at: deeper zooms are many more blocks, decided when first viewed.
const labelPrewarmMaxZoom = 15

// runLabels clears or prewarms a basemap's stored label blocks, returning
// the exit code.
func runLabels(db database.StorageEngine, source string, clearBlocks bool, prewarm string, workers int) int {
	set, err := labelsOf(db, source)
	if err != nil {
		logger.Log(logger.LVL_ERROR, fmt.Sprintf("labels of %s: %v", source, err))
		logger.Stop()

		return 1
	}

	if clearBlocks {
		if err := set.blocks.Clear(); err != nil {
			logger.Log(logger.LVL_ERROR, fmt.Sprintf("clearing label blocks: %v", err))
			logger.Stop()

			return 1
		}
		logger.Log(logger.LVL_APP, fmt.Sprintf("%s label blocks cleared", set.name))
	}

	if prewarm != "" {
		// "all": the whole National Grid, the 100km squares with data only
		minE, minN, maxE, maxN := 0.0, 0.0, 700000.0, 1300000.0
		include := set.include

		if prewarm != "all" {
			include = nil
			if _, err := fmt.Sscanf(prewarm, "%f,%f,%f,%f", &minE, &minN, &maxE, &maxN); err != nil {
				logger.Log(logger.LVL_ERROR, fmt.Sprintf("-labels-prewarm wants minE,minN,maxE,maxN or all: %v", err))
				logger.Stop()

				return 2
			}
		}

		if err := set.blocks.Prewarm(set.zooms, minE, minN, maxE, maxN, workers, include); err != nil {
			logger.Log(logger.LVL_ERROR, fmt.Sprintf("prewarming label blocks: %v", err))
			logger.Stop()

			return 1
		}
	}

	logger.Stop()

	return 0
}

// profileIDs are the basemaps with labels, sorted.
func profileIDs() []string {
	ids := make([]string, 0, len(basemap.Profiles)+1)
	for id := range basemap.Profiles {
		ids = append(ids, id)
	}

	ids = append(ids, zoomstack.LabelNamespace)

	sort.Strings(ids)

	return ids
}

// defaultPort is the database port for an engine when -dbport is not given:
// for MySQL, the instance kept for the map data (10.0.105.2:3308), apart from
// the shared instance on 3307.
func defaultPort(engine string) string {
	if engine == "mysql" {
		return "3308"
	}

	return "5432"
}

func gracefulExit() {
	// Setting up signal capturing
	signal.Notify(globvar.Stop, os.Interrupt)

	// Waiting for SIGINT (pkill -2)
	<-globvar.Stop

	logger.Log(
		logger.LVL_APP,
		"received sigterm",
	)

	// Stop HTTP service
	api.Stop()

	<-globvar.Http

	// Report how long the app ran for
	end := time.Now()
	diff := end.Sub(start)
	out := time.Time{}.Add(diff)

	// Log how long things took
	logger.Log(
		logger.LVL_APP,
		fmt.Sprintf("App ended %s", end.Format("15h 04m 05s")),
	)
	logger.Log(
		logger.LVL_APP,
		fmt.Sprintf("App ran for %s", out.Format("15h 04m 05s")),
	)

	// Finally stop our logger
	logger.Stop()
}
