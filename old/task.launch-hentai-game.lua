local sysutils = require "sysutils"

local games_dir = sys.Directory("D:\\HentaiLibrary")


local function launch_hentai_game(args)

	local id = args.id
	
	local meta = loadfile(games_dir.fullpath .. "\\" .. id .. "\\meta.lua"
	local data
	if meta then
		data = meta()
	end
	
	local proc_command = string.format("'%s\\%s\\%s'", games_dir.fullpath, id, data.executable)
	local proc = sysutils.Process(proc_command)
	local task = proc:spawn()
	print("Launching game...")
	
	local result = {
		status = nil,
	}
	
	while not proc.terminated do
		sleep(100)
		result.status = await(task)
	end
	
	return result
end


return launch_hentai_game
