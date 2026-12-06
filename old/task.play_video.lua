local sysutils = require "sysutils"
local ini = require "ini"


local MOVIE_META = "E:\\Videos\\Filme\\_meta.lua"


local function find_vlc()
	local p = sys.registry.read("HKEY_LOCAL_MACHINE", "SOFTWARE\\VideoLAN\\VLC", "")
	local file = sys.File(p)
	if file.exists then
		return file
	end
	return nil
end


local function load_meta_files_per_type(media_type)
	local result = {}
	if media_type == "movie" then
		local fn = loadfile(MOVIE_META)
		result = fn()
	end
	
	return result
end


local function play_video(args)
	local vlc = find_vlc()
	if not vlc then error("can't find VLC...") end
	
	local meta_data = load_meta_files_per_type(args.type)
	local media_id = args.id
	
	local result = {
		status = nil,
	}
	
	if meta_data[media_id] ~= nil then
	
		local d = meta_data[media_id]
		
		local proc_command = string.format("%q %q", vlc.fullpath, d.file)
		if args.fullscreen then
			proc_command = proc_command .. " --fullscreen"
		end
		local proc = sysutils.Process(proc_command)
		local task = proc:spawn()
		print("Playing video in VLC...")
		
		while not proc.terminated do
			sleep(100)
			result.status = await(task)
		end
		
	else
		print("Film nicht genfunden!")
	end
	
	return result
end


return play_video
