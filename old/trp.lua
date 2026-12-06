-- (T)ask (R)unner (P)rotocol

local ui = require "ui"
local sysutils = require "sysutils"

local PROTOCOL = "trp"


local function hex_to_char(x)
  return string.char(tonumber(x, 16))
end


local function urldecode(url)
  if url == nil then
    return
  end
  url = url:gsub("+", " ")
  url = url:gsub("%%(%x%x)", hex_to_char)
  return url
end


local function get_self_execution_command()
	local this_file = sys.File(arg[0])
	local dir = this_file.directory
	
	local command = ""
	
	if this_file.extension == ".lua" then
		command = string.format([[%q %q "%%1"]], arg[-1], this_file.fullpath)
	elseif this_file.extension == ".exe" then
		command = string.format([[%q "%%1"]], this_file.fullpath)
	end
	
	return command
end


local function parse_task(inp)
	if inp:match(".*/$") then
		inp = inp:sub(0, #inp-1)
	end
	return inp:gsub("/", "."):gsub("-", "_")
end


local function parse_args(inp)
	print("[parse_args] Input: " .. inp)
	local args = {}
	local parts = inp:split("&")
	for _, a in ipairs(parts) do
		local p = a:split("=")
		if #p == 2 then
			args[p[1]] = urldecode(p[2])
		end
	end
	return args
end


local function find_task(definition)
	local this_file = sys.File(arg[0])
	local dir = this_file.directory
	local script = sys.File(dir.fullpath .. "\\task." .. definition .. ".lua")
	print(script.fullpath)
	
	assert(script.exists)
	local f = assert(loadfile(script.fullpath))
	local task = f()
	return task
end


local function load_data(command)
	print("Command: " .. command)
	local parts = command:split(":")
	if parts[1] ~= PROTOCOL:lower() then return false end
	local t = parts[2]:gsub("^//(.*)", "%1")
	
	local d = t:split("?")
	
	local task_definition = parse_task(d[1])
	for _, t in ipairs(task_definition) do
		print(t)
	end
	
	local task_arguments = parse_args(d[2])
	for k, v in pairs(task_arguments) do
		print(k, v)
	end
	
	local task = find_task(task_definition)
	if task == nil or type(task) ~= "function" then
		error("No proper task found.")
	end
	
	local result = task(task_arguments)
	
	return result
end


local function print_info()end


local function register_handler()
	ui.info(get_self_execution_command())
	if not sysutils.isadmin then
		error("administrative permissions are required to register the url handler.")
	else
		sys.registry.write("HKEY_CLASSES_ROOT", PROTOCOL, "", "URL:" .. PROTOCOL)
		sys.registry.write("HKEY_CLASSES_ROOT", PROTOCOL, "URL Protocol", "")
		sys.registry.write(
			"HKEY_CLASSES_ROOT",
			PROTOCOL .. "\\shell\\open\\command",
			"",
			get_self_execution_command()
		)
	end
end


local function main()
	local command = arg[1]
	
	local result = {
		status = 0
	}
	
	if command:lower() == "info" then
		print_info()
	elseif command:lower() == "register" then
		result.status = register_handler()
	else
		result = load_data(command)	
	end
	return result.status
end

os.exit(main() or 0)
